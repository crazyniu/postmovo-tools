package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
	"github.com/postmovo/postmovo/apps/cli/internal/output"
)

func mediaCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "media", Short: "Upload and manage pictures, films and documents"}
	cmd.AddCommand(mediaUploadCommand(), mediaListCommand(), mediaUpdateCommand(), mediaUsageCommand(), mediaStorageCommand(),
		mediaDeleteCommand(), mediaRestoreCommand(), mediaPrepareImageCommand())
	return cmd
}

func mediaPath(id string) string { return "/media/" + url.PathEscape(id) }

func mediaUploadCommand() *cobra.Command {
	var altText string
	cmd := &cobra.Command{
		Use: "upload <file>", Short: "Upload a file to the library", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			endProgress := showProgress(cfg, client)
			media, err := client.UploadFile(cmd.Context(), workspaceID, args[0], altText)
			endProgress()
			if err != nil {
				return err
			}
			return writerOf(cfg).ResultRows(media, []string{"ID", "URL", "ALT"}, [][]string{{media.View.ID, media.View.URL, media.View.AltText}})
		},
	}
	cmd.Flags().StringVar(&altText, "alt", "", "description for people who do not see the file")
	return cmd
}

// showProgress shows a person how much of a file was sent. The returned
// function ends the line.
func showProgress(cfg *config.Settings, client *api.Client) func() {
	if cfg.AsJSON || cfg.Quiet || !output.IsTerminal(cfg.Stderr) {
		return func() {}
	}
	shown := int64(-1)
	client.UploadProgress = func(sent, total int64) {
		if percent := sent * 100 / max(total, 1); percent != shown {
			shown = percent
			_, _ = fmt.Fprintf(cfg.Stderr, "\rUploading %3d%%", percent)
		}
	}
	return func() {
		if shown >= 0 {
			_, _ = fmt.Fprintln(cfg.Stderr)
		}
	}
}

func mediaListCommand() *cobra.Command {
	var limit int
	var search string
	var unused, trash bool
	cmd := &cobra.Command{
		Use: "list", Short: "List the files of the library", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			ctx, limit := listPages(cmd, limit)
			query := pageQuery(map[string]string{"workspace_id": workspaceID, "search": search}, limit, 0)
			if unused {
				query.Set("filter", "unused")
			}
			if trash {
				query.Set("lifecycle", "trash")
			}
			type file struct {
				ID        string `json:"id"`
				Filename  string `json:"original_filename"`
				Size      int64  `json:"size"`
				AltText   string `json:"alt_text"`
				CreatedAt string `json:"created_at"`
			}
			_, answer, err := api.Call[struct {
				Media []api.Item[file] `json:"media"`
			}](ctx, client, http.MethodGet, "/media", query, nil)
			if err != nil {
				return err
			}
			return showList(cfg, answer.Media, []string{"ID", "FILENAME", "SIZE", "ALT", "CREATED"}, "", func(item api.Item[file]) []string {
				return []string{item.View.ID, item.View.Filename, strconv.FormatInt(item.View.Size, 10), shortText(item.View.AltText, 80), item.View.CreatedAt}
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "how many files to list")
	cmd.Flags().StringVar(&search, "search", "", "words in the file name, the description or a tag")
	cmd.Flags().BoolVar(&unused, "unused", false, "show only files that no post uses")
	cmd.Flags().BoolVar(&trash, "trash", false, "show the files in the trash")
	addAllPagesFlag(cmd)
	return cmd
}

func mediaUpdateCommand() *cobra.Command {
	var altText string
	cmd := &cobra.Command{
		Use: "update <media-id>", Short: "Change the description of a file", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("alt") {
				return errors.New("pass --alt with the new description; an empty one takes it away")
			}
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if err := client.SetAltText(cmd.Context(), args[0], altText); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": args[0], "alt_text": altText, "status": "updated"}, "Updated media %s.", args[0])
		},
	}
	cmd.Flags().StringVar(&altText, "alt", "", "description for people who do not see the file")
	return cmd
}

func mediaUsageCommand() *cobra.Command {
	return &cobra.Command{
		Use: "usage <media-id>", Short: "List where a file is used", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			type use struct {
				Kind        string `json:"kind"`
				ID          string `json:"id"`
				Label       string `json:"label"`
				Status      string `json:"status"`
				ScheduledAt string `json:"scheduled_at"`
			}
			_, answer, err := api.Call[struct {
				Usage []api.Item[use] `json:"usage"`
			}](cmd.Context(), client, http.MethodGet, mediaPath(args[0])+"/usage", nil, nil)
			if err != nil {
				return err
			}
			return showList(cfg, answer.Usage, []string{"KIND", "ID", "LABEL", "STATUS", "SCHEDULED"}, "", func(item api.Item[use]) []string {
				return []string{item.View.Kind, item.View.ID, item.View.Label, item.View.Status, item.View.ScheduledAt}
			})
		},
	}
}

func mediaStorageCommand() *cobra.Command {
	return &cobra.Command{
		Use: "storage", Short: "Show how much room the files take", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, storage, err := api.Call[struct {
				UsedBytes     int64 `json:"used_bytes"`
				AssetCount    int64 `json:"asset_count"`
				InternalBytes int64 `json:"internal_bytes"`
				LimitBytes    int64 `json:"limit_bytes"`
				DirectUpload  bool  `json:"direct_upload_supported"`
			}](cmd.Context(), client, http.MethodGet, "/media/storage", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			row := []string{fmt.Sprint(storage.UsedBytes), fmt.Sprint(storage.AssetCount), fmt.Sprint(storage.InternalBytes), fmt.Sprint(storage.LimitBytes), yesOrNo(storage.DirectUpload)}
			return writerOf(cfg).ResultRows(raw, []string{"USED BYTES", "ASSETS", "INTERNAL BYTES", "LIMIT BYTES", "DIRECT UPLOAD"}, [][]string{row})
		},
	}
}

func mediaDeleteCommand() *cobra.Command {
	return &cobra.Command{
		Use: "delete <media-id>", Short: "Put a file into the trash", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if err := askYes(cfg, fmt.Sprintf("Delete media %s?", args[0])); err != nil {
				return err
			}
			if _, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodDelete, mediaPath(args[0]), nil, nil); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": args[0], "status": "deleted"}, "Deleted media %s.", args[0])
		},
	}
}

func mediaRestoreCommand() *cobra.Command {
	return &cobra.Command{
		Use: "restore <media-id>", Short: "Take a file out of the trash", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if _, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodPost, mediaPath(args[0])+"/restore", nil, nil); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": args[0], "status": "restored"}, "Restored media %s.", args[0])
		},
	}
}

func mediaPrepareImageCommand() *cobra.Command {
	var account, profile, settingsFile, altText string
	cmd := &cobra.Command{
		Use: "prepare-image <media-id>", Short: "Make a copy of a picture in the form a network takes", Args: cobra.ExactArgs(1),
		Long: "Make a copy of a picture in the form a network takes. The copy gets an ID of its own, and the original stays.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			request := struct {
				AccountID     string                     `json:"account_id"`
				OutputProfile string                     `json:"output_profile"`
				Settings      map[string]json.RawMessage `json:"settings,omitempty"`
				AltText       string                     `json:"alt_text,omitempty"`
			}{OutputProfile: profile, AltText: altText}
			if settingsFile != "" {
				data, err := os.ReadFile(settingsFile)
				if err != nil {
					return err
				}
				if err := json.Unmarshal(plainText(data), &request.Settings); err != nil {
					return fmt.Errorf("%s must hold a JSON object: %w", settingsFile, err)
				}
			}
			if request.AccountID, err = resolveAccount(cmd, client, workspaceID, account); err != nil {
				return err
			}
			raw, answer, err := api.Call[struct {
				Media api.Media `json:"media"`
			}](cmd.Context(), client, http.MethodPost, mediaPath(args[0])+"/prepare-image", nil, request)
			if err != nil {
				return err
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "URL", "ALT"}, [][]string{{answer.Media.ID, answer.Media.URL, answer.Media.AltText}})
		},
	}
	cmd.Flags().StringVar(&account, "account", "", "account the picture is for")
	cmd.Flags().StringVar(&profile, "output-profile", "", "form of post, as \"postmovo provider capabilities\" lists it under OUTPUT")
	cmd.Flags().StringVar(&settingsFile, "settings-file", "", "JSON file with settings of the network")
	cmd.Flags().StringVar(&altText, "alt", "", "description of the copy; without it, it keeps the one of the original")
	_ = cmd.MarkFlagRequired("account")
	_ = cmd.MarkFlagRequired("output-profile")
	return cmd
}
