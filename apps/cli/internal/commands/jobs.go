package commands

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

func jobsCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "jobs", Short: "See the work PostMovo does in the background"}
	cmd.AddCommand(jobsListCommand())
	return cmd
}

func jobsListCommand() *cobra.Command {
	var status string
	var limit, offset int
	cmd := &cobra.Command{
		Use: "list", Short: "List background jobs, the newest first", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			workspaceID, err := chosenWorkspaceID(cmd.Context(), cfg, client)
			if err != nil && !errors.Is(err, errNoWorkspace) {
				return err
			}
			type job struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Status   string `json:"status"`
				RunAt    string `json:"run_at"`
				Attempts int    `json:"attempts"`
			}
			ctx, limit := listPages(cmd, limit)
			_, jobs, err := api.Call[[]api.Item[job]](ctx, client, http.MethodGet, "/jobs", pageQuery(map[string]string{"workspace_id": workspaceID, "status": status}, limit, offset), nil)
			if err != nil {
				return err
			}
			return showList(cfg, *jobs, []string{"ID", "TYPE", "STATUS", "RUN_AT", "ATTEMPTS"}, "", func(item api.Item[job]) []string {
				return []string{item.View.ID, item.View.Type, item.View.Status, item.View.RunAt, strconv.Itoa(item.View.Attempts)}
			})
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "show one state: pending, processing, completed or failed")
	cmd.Flags().IntVar(&limit, "limit", 0, "how many jobs to list")
	cmd.Flags().IntVar(&offset, "offset", 0, "how many jobs to skip")
	addAllPagesFlag(cmd)
	return cmd
}
