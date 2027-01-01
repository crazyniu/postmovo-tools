package commands

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/accountpicker"
	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/auth"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

// facts print as a JSON object, or as a table with a line for each. Lists stand
// only in the JSON.
type facts []fact

type fact struct {
	key   string
	value any
}

// known leaves out texts and lists that are empty.
func (f facts) known() facts {
	return slices.DeleteFunc(f, func(item fact) bool {
		value := reflect.ValueOf(item.value)
		return (value.Kind() == reflect.String || value.Kind() == reflect.Slice) && value.Len() == 0
	})
}

// MarshalJSON keeps the order.
func (f facts) MarshalJSON() ([]byte, error) {
	parts := make([][]byte, len(f))
	for i, item := range f {
		value, err := json.Marshal(item.value)
		if err != nil {
			return nil, err
		}
		parts[i] = fmt.Appendf(nil, "%q:%s", item.key, value)
	}
	return slices.Concat([]byte("{"), bytes.Join(parts, []byte(",")), []byte("}")), nil
}

func (f facts) print(cfg *config.Settings) error {
	var rows [][]string
	for _, item := range f {
		switch value := item.value.(type) {
		case bool:
			rows = append(rows, []string{item.key, yesOrNo(value)})
		case string, int:
			rows = append(rows, []string{item.key, fmt.Sprint(value)})
		}
	}
	return writerOf(cfg).ResultRows(f, []string{"KEY", "VALUE"}, rows)
}

func doctorCommand() *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "Check the settings on this computer without asking the server", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadAnyProfile(cmd)
			if cfg == nil {
				return err
			}
			issues := []string{}
			note := func(err error) {
				if err != nil {
					issues = append(issues, redact(err.Error()))
				}
			}
			note(cmp.Or(err, cfg.CheckProfile()))
			_, err = api.CheckAddress(cfg.Instance)
			note(err)
			token, source, err := tokenOf(cfg)
			note(err)
			workspace := cmp.Or(cfg.Workspace, cfg.Profile.WorkspaceName, cfg.Profile.WorkspaceID)
			result := facts{
				{"cli_version", cmd.Root().Version}, {"platform", runtime.GOOS + "/" + runtime.GOARCH},
				{"profile", cfg.ProfileName}, {"instance", redact(cfg.Instance)}, {"instance_configured", cfg.InstanceGiven},
				{"token_configured", token != ""}, {"token_source", source},
				{"workspace", workspace}, {"workspace_configured", workspace != ""},
				{"config_path", cfg.Path}, {"credential_path", cfg.CredentialsPath()},
				{"ready", len(issues) == 0}, {"issues", issues},
			}
			if err := result.print(cfg); err != nil || len(issues) == 0 {
				return err
			}
			return errors.New(strings.Join(issues, "\n"))
		},
	}
}

func instanceDiagnosticsCommand() *cobra.Command {
	var deployment, provider, logsFile string
	cmd := &cobra.Command{
		Use: "diagnostics", Short: "Collect what helps to find a fault, without secrets", Args: cobra.NoArgs,
		Long: "Collect what helps to find a fault: settings, the state of the server, the workspaces and networks, and the end of a log file. Keys, passwords and secrets are taken out. Read it before you send it to someone.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadAnyProfile(cmd)
			if cfg == nil {
				return err
			}
			found := diagnosis{}
			found.note(cmp.Or(err, cfg.CheckProfile()))
			token, source, err := tokenOf(cfg)
			if !errors.Is(err, auth.ErrSignInNeeded) {
				found.note(err)
			}
			found.askServer(cmd, cfg, token)
			result := facts{
				{"cli_version", cmd.Root().Version}, {"platform", runtime.GOOS + "/" + runtime.GOARCH},
				{"profile", cfg.ProfileName}, {"instance", redact(cfg.Instance)},
				{"config_path", cfg.Path}, {"credential_path", cfg.CredentialsPath()},
				{"deployment_method", deployment}, {"provider", provider}, {"token", token != ""}, {"token_source", source},
				{"health", found.health}, {"ready", found.ready}, {"database", found.database},
				{"authenticated", found.email != ""}, {"user_email", found.email},
				{"workspace", cmp.Or(cfg.Workspace, cfg.Profile.WorkspaceName, cfg.Profile.WorkspaceID)}, {"workspace_count", found.workspaces},
				{"provider_summary", summarize(found.providers)}, {"provider_status", statusOf(provider, found.providers)}, {"provider_catalog", found.providers},
			}
			var lines []string
			if logsFile != "" {
				lines, err = logTail(logsFile)
				found.note(err)
				result = append(result, fact{"log_file", logsFile}, fact{"log_tail_line_cap", logTailLines}, fact{"redacted_log_tail", lines})
			}
			result = append(result, fact{"errors", found.errors}).known()
			if err := result.print(cfg); err != nil {
				return err
			}
			p := writerOf(cfg)
			if len(lines) > 0 {
				p.Line("\nLOG\n%s", strings.Join(lines, "\n"))
			}
			if len(found.errors) > 0 {
				p.Line("\nERRORS\n%s", strings.Join(found.errors, "\n"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&deployment, "deployment", "", "how this PostMovo is run, for example docker")
	cmd.Flags().StringVar(&provider, "provider", "", "network to report on")
	cmd.Flags().StringVar(&logsFile, "logs-file", "", "log file of the server; its last 100 lines are added")
	return cmd
}

// diagnosis is what the server says about itself and the key.
type diagnosis struct {
	health, ready, database, email string
	workspaces                     int
	providers                      []api.Item[provider]
	errors                         []string
}

func (d *diagnosis) note(err error) {
	if err != nil {
		d.errors = append(d.errors, redact(err.Error()))
	}
}

func (d *diagnosis) askServer(cmd *cobra.Command, cfg *config.Settings, token string) {
	d.health, d.ready, d.database = "unknown", "unknown", "unknown"
	if _, err := api.CheckAddress(cfg.Instance); err != nil {
		d.note(err)
		return
	}
	ctx, client := cmd.Context(), newClient(cmd, cfg.Instance, token)
	state := func(err error, good string) string {
		if err != nil {
			d.note(err)
			return "error"
		}
		return good
	}
	d.health = state(client.Healthy(ctx), "ok")
	database, err := client.CheckReady(ctx)
	d.ready, d.database = state(err, "ready"), cmp.Or(database, d.database)
	if token == "" {
		return
	}
	_, person, err := api.Call[struct {
		Email string `json:"email"`
	}](ctx, client, http.MethodGet, "/auth/me", nil, nil)
	if d.note(err); err == nil {
		d.email = person.Email
	}
	workspaces, err := client.Workspaces(ctx)
	d.note(err)
	d.workspaces = len(workspaces)
	d.providers, err = listProviders(ctx, client)
	d.note(err)
}

// summarize counts the networks by their state, the known states first.
func summarize(providers []api.Item[provider]) string {
	order := []string{"available", "needs_configuration", "planned", "unknown"}
	counts := map[string]int{}
	var others []string
	for _, item := range providers {
		state := item.View.state()
		if counts[state]++; counts[state] == 1 && !slices.Contains(order, state) {
			others = append(others, state)
		}
	}
	slices.Sort(others)
	var parts []string
	for _, state := range append(order, others...) {
		if counts[state] > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", state, counts[state]))
		}
	}
	return strings.Join(parts, " ")
}

func statusOf(wanted string, providers []api.Item[provider]) string {
	if wanted == "" || len(providers) == 0 {
		return ""
	}
	bare := func(name string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "", "/", "", ":", "").Replace(accountpicker.Network(name))
	}
	for _, entry := range providers {
		item := entry.View
		for _, name := range []string{item.Platform, item.DisplayName, item.Name, item.InstanceURL} {
			if name != "" && bare(name) == bare(wanted) {
				configured := "not configured"
				if item.Configured {
					configured = "configured"
				}
				return fmt.Sprintf("%s: %s (%s)", cmp.Or(item.DisplayName, item.Platform), item.state(), configured)
			}
		}
	}
	return wanted + ": not found"
}

const logTailLines = 100

// logTail reads the last lines of a file without its secrets.
func logTail(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var lines []string
	for reader := bufio.NewReader(file); ; {
		line, err := reader.ReadString('\n')
		if line != "" {
			lines = append(lines, strings.TrimRight(line, "\r\n"))
			lines = lines[max(0, len(lines)-logTailLines):]
		}
		if err == nil {
			continue
		}
		for i := range lines {
			lines[i] = redact(lines[i])
		}
		if errors.Is(err, io.EOF) {
			err = nil
		}
		return lines, err
	}
}

const (
	secretName = `[\w.-]*(?:token|secret|password|passwd|passphrase|api[-_ ]?key|encryption[-_ ]?key|postmovo_\w*key)[\w.-]*`
	// A value ends with its quote, also in JSON inside of JSON. Without a
	// closing quote everything up to the end belongs to it.
	secretValue = `(?:"(?:[^"\\]|\\.)*"?|'(?:[^'\\]|\\.)*'?|\\".*?(?:\\"|$)|(?:(?:bearer|basic)\s+)?[^\s,;&}\]]+)`
)

var secrets = []struct {
	pattern *regexp.Regexp
	instead string
}{
	{regexp.MustCompile(`(?i)(` + secretName + `(?:\\?["'])?\s*[:=]\s*)` + secretValue), "${1}[redacted]"},
	{regexp.MustCompile(`(?i)(--token\s+)` + secretValue), "${1}[redacted]"},
	{regexp.MustCompile(`(?i)(authorization(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?(?:(?:bearer|basic)\s+)?)[^\s"'\\,;]+`), "${1}[redacted]"},
	{regexp.MustCompile(`(?i)(\bbearer\s+)[^\s"'\\,;]+`), "${1}[redacted]"},
	{regexp.MustCompile(`(://)[^/\s]*:[^/\s]*@`), "${1}[redacted]@"},
	{regexp.MustCompile(`\bop_[\w-]+`), "[redacted]"},
}

func redact(text string) string {
	for _, secret := range secrets {
		text = secret.pattern.ReplaceAllString(text, secret.instead)
	}
	return text
}
