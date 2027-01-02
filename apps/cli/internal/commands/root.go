// Package commands holds the commands of the program postmovo.
package commands

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/auth"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
	"github.com/postmovo/postmovo/apps/cli/internal/output"
	"github.com/postmovo/postmovo/apps/cli/internal/schedule"
)

// Root builds the whole command tree.
func Root(version string) *cobra.Command {
	root := &cobra.Command{
		Use: "postmovo", Short: "Plan, publish and measure social posts from the command line", Version: version,
		Long: "Plan, publish and measure social posts from the command line.\n\n" +
			"Sign in with `postmovo auth login`, choose a workspace with `postmovo workspace use`, then create a post with `postmovo post create`.",
		SilenceErrors: true, SilenceUsage: true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.SetVersionTemplate("postmovo {{.Version}}\n")
	config.AddFlags(root.PersistentFlags())
	root.AddCommand(
		authCommand(), instanceCommand(), doctorCommand(), workspaceCommand(), accountCommand(), providerCommand(),
		postCommand(), threadCommand(), scheduleCommand(), queueCommand(), approvalCommand(), mediaCommand(),
		tagCommand(), templateCommand(), snippetCommand(), savedReplyCommand(), feedCommand(), inboxCommand(), automationCommand(), linkCommand(),
		analyticsCommand(), webhookCommand(), discordCommand(), jobsCommand(), usageCommand(), aPICommand(),
		completionCommand(), versionCommand(),
	)
	finishTree(root)
	return root
}

// finishTree gives every command what all of them share.
func finishTree(parent *cobra.Command) {
	for _, cmd := range parent.Commands() {
		run := cmd.RunE
		if run == nil {
			run = refuseUnknownCommand
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if err := run(cmd, args); !errors.Is(err, errCanceled) {
				return err
			}
			return nil
		}
		if cmd.Example != "" { // Cobra prints it as it is, below indented lines
			cmd.Example = exampleIndent + strings.ReplaceAll(cmd.Example, "\n", "\n"+exampleIndent)
		}
		finishTree(cmd)
	}
}

const exampleIndent = "  "

// refuseUnknownCommand makes a misspelled command below a group fail. Cobra
// prints the help instead and reports success, which a script takes for done.
func refuseUnknownCommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	return fmt.Errorf("unknown command %q for %q; see `%s --help`", args[0], cmd.CommandPath(), cmd.CommandPath())
}

func versionCommand() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "Print the version", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), cmd.Root().Version)
			return err
		},
	}
}

func completionCommand() *cobra.Command {
	return &cobra.Command{
		Use: "completion <bash|zsh|fish|powershell>", Short: "Print the script that completes commands in your shell",
		Args: cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs), ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Long: "Print the script that completes commands in your shell. Load it in every new shell:\n\n" +
			"  bash        postmovo completion bash > ~/.local/share/bash-completion/completions/postmovo\n" +
			"  zsh         postmovo completion zsh > \"${fpath[1]}/_postmovo\"\n" +
			"  fish        postmovo completion fish > ~/.config/fish/completions/postmovo.fish\n" +
			"  PowerShell  postmovo completion powershell | Out-String | Invoke-Expression   (in your $PROFILE)",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, out := cmd.Root(), cmd.OutOrStdout()
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(out, true)
			case "zsh":
				return root.GenZshCompletion(out)
			case "fish":
				return root.GenFishCompletion(out, true)
			default:
				return root.GenPowerShellCompletionWithDesc(out)
			}
		},
	}
}

// loadAnyProfile reads the configuration for the commands that make, change
// or examine profiles. The others use loadConfig.
func loadAnyProfile(cmd *cobra.Command) (*config.Settings, error) {
	cfg, err := config.Load(cmd.Flags())
	if cfg != nil {
		cfg.Stdin, cfg.Stdout, cfg.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
	}
	return cfg, err
}

func loadConfig(cmd *cobra.Command) (*config.Settings, error) {
	cfg, err := loadAnyProfile(cmd)
	if err == nil {
		err = cfg.CheckProfile()
	}
	return cfg, err
}

func storesOf(cfg *config.Settings) auth.Stores {
	return auth.Stores{Keyring: auth.KeysInKeyring(), File: auth.KeysInFile(cfg.CredentialsPath()), Insecure: cfg.InsecureStorage}
}

const givenToken = "flag/env"

// serverOf is the server a profile was made for, and its key and workspace with it.
func serverOf(profile config.Profile) string {
	return cmp.Or(strings.TrimSpace(profile.Instance), config.DefaultInstance)
}

// tokenOf is the key the commands use and the store it comes from. The store
// is named also when there is no key in it. A stored key goes only to the server
// that gave it, also when this one command names another.
func tokenOf(cfg *config.Settings) (token, store string, err error) {
	if cfg.Token != "" {
		return cfg.Token, givenToken, nil
	}
	if own := serverOf(cfg.Profile); !sameServer(own, cfg.Instance) {
		return "", "", fmt.Errorf("%w\nThe key of the profile %s is for %s. For %s add a profile with `postmovo instance add <name> <address>`",
			auth.ErrSignInNeeded, cfg.ProfileName, own, cfg.Instance)
	}
	token, from, err := storesOf(cfg).Token(cfg.ProfileName)
	if from != nil {
		store = from.Name()
	}
	return token, store, err
}

func newClient(cmd *cobra.Command, address, token string) *api.Client {
	client := api.New(address, token)
	client.UserAgent = "postmovo-cli/" + cmd.Root().Version
	return client
}

func signedInRuntime(cmd *cobra.Command) (*config.Settings, *api.Client, error) {
	cfg, err := loadConfig(cmd)
	if err != nil {
		return nil, nil, err
	}
	token, _, err := tokenOf(cfg)
	if err != nil {
		return nil, nil, err
	}
	return cfg, newClient(cmd, cfg.Instance, token), nil
}

func signedInWorkspace(cmd *cobra.Command) (*config.Settings, *api.Client, string, error) {
	cfg, client, err := signedInRuntime(cmd)
	if err != nil {
		return nil, nil, "", err
	}
	workspaceID, err := chosenWorkspaceID(cmd.Context(), cfg, client)
	return cfg, client, workspaceID, err
}

type workspaceSettings struct {
	Timezone string `json:"timezone"`
}

// signedInFor adds the zone in which the workspace writes its times: its own,
// else the one of the profile, else the one of this computer.
func signedInFor(cmd *cobra.Command) (*config.Settings, *api.Client, string, *workspaceSettings, error) {
	cfg, client, workspaceID, err := signedInWorkspace(cmd)
	if err != nil {
		return nil, nil, "", nil, err
	}
	settings, err := settingsIn(cmd, cfg, client, workspaceID)
	return cfg, client, workspaceID, settings, err
}

// signedInForPost is signedInFor the workspace of a post, whichever one is
// chosen: the times, channels and files of a post are those of its workspace.
func signedInForPost(cmd *cobra.Command, postID string) (*config.Settings, *api.Client, *api.Publication, *workspaceSettings, error) {
	cfg, client, err := signedInRuntime(cmd)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	post, err := client.ReadPublication(cmd.Context(), postID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	settings, err := settingsIn(cmd, cfg, client, post.WorkspaceID)
	return cfg, client, post, settings, err
}

func settingsIn(cmd *cobra.Command, cfg *config.Settings, client *api.Client, workspaceID string) (*workspaceSettings, error) {
	settings, err := readWorkspaceSettings(cmd.Context(), client, workspaceID)
	if err != nil {
		return nil, err
	}
	if schedule.Location(settings.Timezone) == nil {
		settings.Timezone = cfg.Profile.Timezone
	}
	return settings, nil
}

// errNoWorkspace is told apart from other failures by commands that can do
// without one.
var errNoWorkspace = errors.New("no workspace is chosen: run `postmovo workspace use <name>`, or name one with --workspace")

// chosenWorkspaceID finds the workspace of a command. It asks the server only
// when the profile does not know the ID yet.
func chosenWorkspaceID(ctx context.Context, cfg *config.Settings, client *api.Client) (string, error) {
	wanted, profile := cfg.Workspace, cfg.Profile
	if !sameServer(serverOf(profile), cfg.Instance) {
		profile.WorkspaceID, profile.WorkspaceName = "", ""
	}
	if wanted == "" || wanted == profile.WorkspaceID || wanted == profile.WorkspaceName {
		if profile.WorkspaceID != "" {
			return profile.WorkspaceID, nil
		}
		if wanted == "" {
			wanted = profile.WorkspaceName
		}
	}
	if wanted == "" {
		return "", errNoWorkspace
	}
	workspace, err := workspaceNamed(ctx, client, wanted)
	if err != nil {
		return "", err
	}
	return workspace.View.ID, nil
}

func workspaceNamed(ctx context.Context, client *api.Client, wanted string) (*api.Item[api.Workspace], error) {
	items, err := client.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, same := range []func(api.Workspace) bool{
		func(workspace api.Workspace) bool { return workspace.ID == wanted },
		func(workspace api.Workspace) bool { return workspace.Name == wanted },
		func(workspace api.Workspace) bool { return strings.EqualFold(workspace.Name, wanted) },
	} {
		var found []api.Item[api.Workspace]
		for _, item := range items {
			if same(item.View) {
				found = append(found, item)
			}
		}
		if len(found) == 1 {
			return &found[0], nil
		}
		if len(found) > 1 {
			ids := make([]string, len(found))
			for i, workspace := range found {
				ids[i] = workspace.View.ID
			}
			return nil, fmt.Errorf("%d workspaces are called %q; use an ID: %s", len(found), wanted, strings.Join(ids, ", "))
		}
	}
	return nil, fmt.Errorf("workspace %q not found; see `postmovo workspace list`", wanted)
}

func writerOf(cfg *config.Settings) *output.Writer {
	return &output.Writer{Out: cfg.Stdout, AsJSON: cfg.AsJSON, Quiet: cfg.Quiet}
}

// showList prints the items as a JSON array or as a table. An empty table can
// be a sentence.
func showList[T any](cfg *config.Settings, items []T, header []string, empty string, row func(T) []string) error {
	p := writerOf(cfg)
	if cfg.AsJSON {
		if items == nil { // [] and not null
			items = []T{}
		}
		return p.JSON(items)
	}
	if len(items) == 0 && empty != "" {
		p.Line("%s", empty)
		return nil
	}
	rows := make([][]string, len(items))
	for i, item := range items {
		rows[i] = row(item)
	}
	p.Rows(header, rows)
	return nil
}

// errCanceled ends a command after a "no". It is no failure.
var errCanceled = errors.New("canceled")

// confirm asks before a change that cannot be taken back.
func askYes(cfg *config.Settings, question string) error {
	if cfg.Yes {
		return nil
	}
	if cfg.AsJSON {
		return errors.New("this needs a yes: add --yes, because --json asks no questions")
	}
	return ask(cfg, question+" [y/N] ", false)
}

// ask returns errCanceled after a "no", and after an empty line unless that
// means yes.
func ask(cfg *config.Settings, question string, emptyIsYes bool) error {
	_, _ = fmt.Fprint(cfg.Stderr, question)
	line, err := readLine(cfg.Stdin)
	if err != nil && line == "" {
		_, _ = fmt.Fprintln(cfg.Stderr)
		return errors.New("no answer: the input ended; add --yes to go on without a question")
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer == "y" || answer == "yes" || answer == "" && emptyIsYes {
		return nil
	}
	writerOf(cfg).Line("Canceled.")
	return errCanceled
}

// readLine reads up to the end of a line and not a byte more, which the next
// question may need.
func readLine(input io.Reader) (string, error) {
	var line []byte
	var next [1]byte
	for {
		n, err := input.Read(next[:])
		if n > 0 {
			if next[0] == '\n' {
				return string(line), nil
			}
			line = append(line, next[0])
		}
		if err != nil {
			return string(line), err
		}
	}
}

const allPagesFlag = "all"

// addAllPagesFlag comes after the flags --cursor and --offset, which it excludes.
func addAllPagesFlag(cmd *cobra.Command) {
	cmd.Flags().Bool(allPagesFlag, false, "read every page of the list")
	for _, other := range []string{"cursor", "offset"} {
		if cmd.Flags().Lookup(other) != nil {
			cmd.MarkFlagsMutuallyExclusive(allPagesFlag, other)
		}
	}
}

// listPages gives the context and page size of a list: with --all every page
// is read, in large ones.
func listPages(cmd *cobra.Command, limit int) (context.Context, int) {
	if all, _ := cmd.Flags().GetBool(allPagesFlag); all {
		return api.WithAllPages(cmd.Context()), 100
	}
	return cmd.Context(), limit
}

// pageQuery holds the filters that are set. A limit of 0 is that of the server.
func pageQuery(filters map[string]string, limit, offset int) url.Values {
	query := url.Values{}
	for name, value := range filters {
		if value != "" {
			query.Set(name, value)
		}
	}
	for name, number := range map[string]int{"limit": limit, "offset": offset} {
		if number != 0 {
			query.Set(name, strconv.Itoa(number))
		}
	}
	return query
}

func someFlagSet(cmd *cobra.Command, names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return cmd.Flags().Changed(name) })
}

func yesOrNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

// firstGiven returns the first text with something to read in it.
func firstGiven(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// preview is the beginning of a text on one line.
func shortText(text string, length int) string {
	letters := []rune(strings.Join(strings.Fields(text), " "))
	if len(letters) <= length {
		return string(letters)
	}
	return strings.TrimRight(string(letters[:length-3]), " ") + "..."
}

func commaParts(text string) []string {
	var parts []string
	for part := range strings.SplitSeq(text, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
