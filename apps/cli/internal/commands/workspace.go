package commands

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

func workspaceCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "workspace", Short: "Choose the workspace that commands work in"}
	cmd.AddCommand(workspaceListCommand(), workspaceUseCommand(), workspaceCreateCommand())
	return cmd
}

func readWorkspaceSettings(ctx context.Context, client *api.Client, workspaceID string) (*workspaceSettings, error) {
	_, settings, err := api.Call[workspaceSettings](ctx, client, http.MethodGet, "/workspaces/"+url.PathEscape(workspaceID)+"/settings", nil, nil)
	return settings, err
}

func workspaceListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List the workspaces your key opens", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			workspaces, err := client.Workspaces(cmd.Context())
			if err != nil {
				return err
			}
			return showList(cfg, workspaces, []string{"CURRENT", "ID", "NAME", "CREATED"}, "", func(item api.Item[api.Workspace]) []string {
				workspace, current := item.View, ""
				wanted := firstGiven(cfg.Workspace, cfg.Profile.WorkspaceID, cfg.Profile.WorkspaceName)
				if wanted == workspace.ID || strings.EqualFold(wanted, workspace.Name) {
					current = "*"
				}
				return []string{current, workspace.ID, workspace.Name, workspace.CreatedAt}
			})
		},
	}
}

func workspaceUseCommand() *cobra.Command {
	return &cobra.Command{
		Use: "use <name-or-id>", Short: "Choose the workspace that is used from now on", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			workspace, err := workspaceNamed(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			return useWorkspace(cfg, workspace, "Using workspace %q.")
		},
	}
}

func workspaceCreateCommand() *cobra.Command {
	return &cobra.Command{
		Use: "create <name>", Short: "Make a workspace and use it from now on", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			_, workspace, err := api.Call[api.Item[api.Workspace]](cmd.Context(), client, http.MethodPost, "/workspaces", nil, map[string]string{"name": args[0]})
			if err != nil {
				return err
			}
			return useWorkspace(cfg, workspace, "Created workspace %q and using it.")
		},
	}
}

func useWorkspace(cfg *config.Settings, workspace *api.Item[api.Workspace], message string) error {
	profile := cfg.Profile
	profile.WorkspaceID, profile.WorkspaceName = workspace.View.ID, workspace.View.Name
	cfg.File.Profiles[cfg.ProfileName] = profile
	if err := cfg.File.Save(); err != nil {
		return err
	}
	return writerOf(cfg).Done(workspace, message, workspace.View.Name)
}
