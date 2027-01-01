package commands

import (
	"cmp"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

func instanceCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "instance", Short: "Manage profiles, each with the address of one PostMovo"}
	cmd.AddCommand(instanceAddCommand(), instanceListCommand(), instanceUseCommand(), instanceRemoveCommand(), instanceHealthCommand(), instanceDiagnosticsCommand())
	return cmd
}

func instanceAddCommand() *cobra.Command {
	return &cobra.Command{
		Use: "add <name> <url>", Short: "Add a profile or change its address", Args: cobra.ExactArgs(2),
		Long: "Add a profile or change its address. A profile that moves to another server is signed out, because its key and workspace belong to the old one.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadAnyProfile(cmd)
			if err != nil {
				return err
			}
			name := strings.TrimSpace(args[0])
			if name == "" {
				return fmt.Errorf("a profile needs a name")
			}
			address, err := api.CheckAddress(args[1])
			if err != nil {
				return err
			}
			profile, known := cfg.File.Profiles[name]
			moved := !known || !sameServer(cmp.Or(profile.Instance, config.DefaultInstance), address)
			if moved {
				// An unknown name can still have a key from a profile of this name
				// that was removed. Without a keyring there is none.
				if err := storesOf(cfg).Forget(name); err != nil && known {
					return fmt.Errorf("the profile still has a key for %s, which cannot be removed: %w", profile.Instance, err)
				}
				profile.WorkspaceID, profile.WorkspaceName, profile.DefaultSet = "", "", ""
			}
			profile.Instance = address
			cfg.File.Profiles[name] = profile
			if err := cfg.File.Save(); err != nil {
				return err
			}
			next := ""
			if moved {
				next = fmt.Sprintf(" Sign in with `postmovo auth login --profile %s`.", name)
			}
			return writerOf(cfg).Done(map[string]string{"profile": name, "instance": address}, "The profile %s uses %s.%s", name, address, next)
		},
	}
}

func sameServer(one, other string) bool {
	first, err := url.Parse(one)
	if err != nil {
		return false
	}
	second, err := url.Parse(other)
	return err == nil && first.Scheme == second.Scheme && strings.EqualFold(first.Host, second.Host)
}

func instanceListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List the profiles", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadAnyProfile(cmd)
			if err != nil {
				return err
			}
			var rows [][]string
			for _, name := range cfg.File.Names() {
				current := ""
				if name == cfg.File.CurrentProfile {
					current = "*"
				}
				rows = append(rows, []string{current, name, cfg.File.Profiles[name].Instance})
			}
			return writerOf(cfg).ResultRows(cfg.File, []string{"CURRENT", "NAME", "URL"}, rows)
		},
	}
}

// knownProfile loads the configuration for a command about one of its profiles.
func knownProfile(cmd *cobra.Command, name string) (*config.Settings, error) {
	cfg, err := loadAnyProfile(cmd)
	if err != nil {
		return nil, err
	}
	if _, known := cfg.File.Profiles[name]; !known {
		return nil, fmt.Errorf("profile %q not found; see `postmovo instance list`", name)
	}
	return cfg, nil
}

func instanceUseCommand() *cobra.Command {
	return &cobra.Command{
		Use: "use <name>", Short: "Choose the profile that is used from now on", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := knownProfile(cmd, args[0])
			if err != nil {
				return err
			}
			cfg.File.CurrentProfile = args[0]
			if err := cfg.File.Save(); err != nil {
				return err
			}
			address := cmp.Or(cfg.File.Profiles[args[0]].Instance, config.DefaultInstance)
			return writerOf(cfg).Done(map[string]string{"profile": args[0], "instance": address}, "Using the profile %s with %s.", args[0], address)
		},
	}
}

func instanceRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use: "remove <name>", Short: "Remove a profile and its key from this computer", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := knownProfile(cmd, args[0])
			if err != nil {
				return err
			}
			if err := storesOf(cfg).Forget(args[0]); err != nil {
				_, _ = fmt.Fprintf(cfg.Stderr, "warning: a key of this profile may stay in the keyring: %v\n", err)
			}
			delete(cfg.File.Profiles, args[0])
			if cfg.File.CurrentProfile == args[0] {
				cfg.File.CurrentProfile = ""
			}
			if err := cfg.File.Save(); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"profile": args[0], "status": "removed"}, "Removed the profile %s.", args[0])
		},
	}
}

func instanceHealthCommand() *cobra.Command {
	return &cobra.Command{
		Use: "health", Short: "Check that PostMovo answers and is ready to work", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			client := newClient(cmd, cfg.Instance, "")
			if err := client.Healthy(cmd.Context()); err != nil {
				return fmt.Errorf("%s does not answer as it should: %w", cfg.Instance, err)
			}
			database, err := client.CheckReady(cmd.Context())
			if err != nil {
				return fmt.Errorf("%s is not ready: %w", cfg.Instance, err)
			}
			return writerOf(cfg).ResultRows(map[string]string{"instance": cfg.Instance, "health": "ok", "ready": "ready", "database": database},
				[]string{"INSTANCE", "HEALTH", "READY", "DATABASE"}, [][]string{{cfg.Instance, "ok", "ready", database}})
		},
	}
}
