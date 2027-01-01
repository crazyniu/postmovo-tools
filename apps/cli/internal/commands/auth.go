package commands

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/auth"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

func authCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "auth", Short: "Sign in, sign out and manage API keys"}
	token := &cobra.Command{Use: "token", Short: "Manage API keys"}
	token.AddCommand(authTokenCreateCommand(), authTokenListCommand(), authTokenRevokeCommand())
	cmd.AddCommand(authLoginCommand(), authStatusCommand(), authLogoutCommand(), token)
	return cmd
}

func authLoginCommand() *cobra.Command {
	var device, noBrowser, withToken, insecure bool
	cmd := &cobra.Command{
		Use: "login [instance]", Short: "Sign in with the browser or an API key", Args: cobra.MaximumNArgs(1),
		Long: "Sign in with the browser, or with an API key from standard input. The key goes into the keyring of your system, and the profile remembers the address and the workspace.",
		Example: "postmovo auth login\n" +
			"postmovo auth login --device\n" +
			"printf '%s\\n' \"$KEY\" | postmovo auth login --with-token",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAnyProfile(cmd)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				cfg.Instance = args[0]
			}
			if cfg.Instance, err = api.CheckAddress(cfg.Instance); err != nil {
				return err
			}
			key := grantedKey{}
			if withToken {
				key.token, err = readToken(cfg)
			} else {
				key, err = signInWithBrowser(cmd, cfg, !device && !noBrowser)
			}
			if err != nil {
				return err
			}
			workspace, err := tryKey(cmd, cfg, key.token)
			if err != nil {
				return err
			}
			if err := keepKey(cfg, key.token, workspace, insecure || cfg.InsecureStorage); err != nil {
				return err
			}
			next := "Choose a workspace with `postmovo workspace use <name>`."
			if workspace.ID != "" {
				next = fmt.Sprintf("Using workspace %q.", workspace.Name)
			}
			return writerOf(cfg).Done(map[string]any{
				"profile": cfg.ProfileName, "instance": cfg.Instance, "workspace": workspace.Name, "expires_at": key.expiresAt,
			}, "Signed in to %s with the profile %s. %s", cfg.Instance, cfg.ProfileName, next)
		},
	}
	cmd.Flags().BoolVar(&device, "device", false, "show the address and code, for signing in on another device")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "do not open a browser")
	cmd.Flags().BoolVar(&withToken, "with-token", false, "read an API key from standard input")
	cmd.Flags().BoolVar(&insecure, "insecure-storage", false, "keep the key unencrypted in a file instead of the keyring")
	return cmd
}

func readToken(cfg *config.Settings) (string, error) {
	line, _ := readLine(cfg.Stdin)
	token := strings.TrimSpace(string(plainText([]byte(line))))
	if token == "" {
		return "", errors.New("no API key came in; --with-token reads one line from standard input")
	}
	return token, nil
}

type grantedKey struct{ token, expiresAt string }

var (
	pollUnit    = time.Second
	openBrowser = startBrowser
)

const defaultPollSeconds = 5

// signInWithBrowser shows a code, which a person confirms on the site, and
// waits for the key. Everything it says goes to standard error, so that the
// result stays readable by scripts.
func signInWithBrowser(cmd *cobra.Command, cfg *config.Settings, open bool) (grantedKey, error) {
	client := newClient(cmd, cfg.Instance, "")
	_, code, err := api.Call[struct {
		VerificationURL string `json:"verification_url"`
		UserCode        string `json:"user_code"`
		DeviceCode      string `json:"device_code"`
		Interval        int    `json:"interval"`
		ExpiresIn       int    `json:"expires_in"`
	}](cmd.Context(), client, http.MethodPost, "/cli/auth/start", nil, map[string]string{
		"client_name": "PostMovo CLI", "client_version": cmd.Root().Version, "client_os": runtime.GOOS + "/" + runtime.GOARCH, "requested_scopes": "cli:full",
	})
	if err != nil {
		return grantedKey{}, err
	}
	_, _ = fmt.Fprintf(cfg.Stderr, "Open %s\nand confirm the code %s\n", code.VerificationURL, code.UserCode)
	if open && safeForBrowser(code.VerificationURL) {
		_ = openBrowser(code.VerificationURL)
	}
	interval := time.Duration(code.Interval) * pollUnit
	if interval <= 0 {
		interval = defaultPollSeconds * pollUnit
	}
	waiting, stop := context.WithTimeout(cmd.Context(), time.Duration(code.ExpiresIn)*pollUnit)
	defer stop()
	for wait := interval; ; {
		select {
		case <-waiting.Done():
			if err := cmd.Context().Err(); err != nil {
				return grantedKey{}, err
			}
			return grantedKey{}, errCodeExpired
		case <-time.After(wait):
		}
		key, err := pollForKey(waiting, client, code.DeviceCode)
		if err == nil && key.token != "" {
			return key, nil
		}
		// One lost answer is no refusal: the code still counts.
		wait = interval
		var answer *api.Error
		if errors.As(err, &answer) && answer.StatusCode == http.StatusTooManyRequests {
			wait = max(interval, answer.RetryAfter)
		} else if err != nil && !api.Interrupted(err) {
			return grantedKey{}, err
		}
	}
}

var errCodeExpired = errors.New("the code has expired; run `postmovo auth login` again")

// pollForKey asks once. No key and no error means: not confirmed yet.
func pollForKey(ctx context.Context, client *api.Client, deviceCode string) (grantedKey, error) {
	_, answer, err := api.Call[struct {
		Status    string `json:"status"`
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}](ctx, client, http.MethodPost, "/cli/auth/poll", nil, map[string]string{"device_code": deviceCode})
	if err != nil {
		return grantedKey{}, err
	}
	switch answer.Status {
	case "approved":
		if answer.Token == "" {
			return grantedKey{}, errors.New("the server confirmed the sign-in but sent no key; run `postmovo auth login` again")
		}
		return grantedKey{answer.Token, answer.ExpiresAt}, nil
	case "authorization_pending":
		return grantedKey{}, nil
	case "access_denied":
		return grantedKey{}, errors.New("the sign-in was refused in the browser")
	case "expired_token":
		return grantedKey{}, errCodeExpired
	default:
		return grantedKey{}, fmt.Errorf("the server answered the sign-in with the state %q", answer.Status)
	}
}

// safeForBrowser keeps a server from having something else started than a page.
func safeForBrowser(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" && parsed.User == nil
}

func startBrowser(address string) error {
	program, args := "xdg-open", []string{address}
	switch runtime.GOOS {
	case "darwin":
		program = "open"
	case "windows":
		program, args = "rundll32", []string{"url.dll,FileProtocolHandler", address}
	}
	// The browser stays open when this program ends.
	return exec.Command(program, args...).Start() //nolint:noctx // a context would close the browser
}

// tryKey reads the workspaces with a new key, and chooses one: the workspace
// the profile had, or the only one there is.
func tryKey(cmd *cobra.Command, cfg *config.Settings, token string) (api.Workspace, error) {
	workspaces, err := newClient(cmd, cfg.Instance, token).Workspaces(cmd.Context())
	var answer *api.Error
	if errors.As(err, &answer) && answer.StatusCode == http.StatusUnauthorized {
		return api.Workspace{}, fmt.Errorf("%s does not accept this key: %w\nCreate one there under Settings > API", cfg.Instance, err)
	}
	if err != nil {
		return api.Workspace{}, err
	}
	for _, workspace := range workspaces {
		if workspace.View.ID == cfg.Profile.WorkspaceID {
			return workspace.View, nil
		}
	}
	if len(workspaces) == 1 {
		return workspaces[0].View, nil
	}
	return api.Workspace{}, nil
}

// keepKey stores a key that works, takes an old one out of the other store and
// makes the profile the current one.
func keepKey(cfg *config.Settings, token string, workspace api.Workspace, insecure bool) error {
	stores := storesOf(cfg)
	store, other := stores.Keyring, stores.File
	if insecure {
		store, other = other, store
	}
	if err := store.Set(cfg.ProfileName, token); err != nil {
		if !insecure {
			return fmt.Errorf("the key works, but it cannot be kept: %w\nSign in again with --insecure-storage to keep it in a file", err)
		}
		return err
	}
	// The file goes before the keyring when keys are read, so an old key in it
	// would win. An old one in the keyring is never read again.
	if err := other.Delete(cfg.ProfileName); err != nil && !insecure {
		return err
	}
	profile := cfg.Profile
	profile.Instance, profile.WorkspaceID, profile.WorkspaceName = cfg.Instance, workspace.ID, workspace.Name
	cfg.File.Profiles[cfg.ProfileName] = profile
	cfg.File.CurrentProfile = cfg.ProfileName
	return cfg.File.Save()
}

func authStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use: "status", Short: "Show whether you are signed in, and where the key lies", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			token, store, err := tokenOf(cfg)
			if err != nil && !errors.Is(err, auth.ErrSignInNeeded) {
				return err
			}
			return writerOf(cfg).ResultRows(map[string]any{
				"profile": cfg.ProfileName, "instance": cfg.Instance, "token": token != "", "store": store, "last_used": nil, "expires_at": nil,
			}, []string{"PROFILE", "INSTANCE", "TOKEN", "STORE"}, [][]string{{cfg.ProfileName, cfg.Instance, yesOrNo(token != ""), store}})
		},
	}
}

func authLogoutCommand() *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Remove the key of the profile from this computer", Args: cobra.NoArgs,
		Long: "Remove the key of the profile from this computer. The key itself keeps working; end it with `postmovo auth token revoke`.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			if err := storesOf(cfg).Forget(cfg.ProfileName); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"profile": cfg.ProfileName, "status": "signed_out"}, "Signed out of the profile %s.", cfg.ProfileName)
		},
	}
}

func keyTime(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

func authTokenListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List API keys", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			_, keys, err := api.Call[[]api.Item[api.Token]](cmd.Context(), client, http.MethodGet, "/api-tokens", nil, nil)
			if err != nil {
				return err
			}
			return showList(cfg, *keys, []string{"ID", "NAME", "PREFIX", "SCOPE", "LAST USED", "EXPIRES", "REVOKED"}, "", func(key api.Item[api.Token]) []string {
				token := key.View
				return []string{token.ID, token.Name, token.Prefix, token.Scope, token.LastUsedAt, keyTime(token.ExpiresAt, "never"), token.RevokedAt}
			})
		},
	}
}

func authTokenRevokeCommand() *cobra.Command {
	return &cobra.Command{
		Use: "revoke <id>", Short: "End an API key for good", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if _, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodDelete, "/api-tokens/"+url.PathEscape(args[0]), nil, nil); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": args[0], "status": "revoked"}, "Revoked key %s.", args[0])
		},
	}
}
