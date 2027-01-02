package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

func inboxCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "inbox", Short: "Read and answer comments, mentions and reviews",
		Long: "Read and answer comments, mentions and reviews. Every answer is JSON.",
	}
	cmd.AddCommand(inboxListCommand(), inboxGetCommand(), inboxRefreshCommand(), inboxMarkReadCommand(), inboxStateCommand(), inboxNoteCommand(), inboxActCommand())
	return cmd
}

// printInbox prints an answer as it came, also without --json.
func printInbox(cfg *config.Settings, answer json.RawMessage) error {
	if len(answer) == 0 || string(answer) == "{}" {
		return writerOf(cfg).JSON(map[string]bool{"updated": true})
	}
	return writerOf(cfg).JSON(answer)
}

type inboxChoice struct {
	kind, accountID, platform, postID string
	archived                          bool
}

func (f *inboxChoice) addFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.kind, "kind", "", "only one kind: comment, mention or review")
	flags.StringVar(&f.accountID, "account-id", "", "only one account, by its ID")
	flags.StringVar(&f.platform, "platform", "", "only one network")
	flags.StringVar(&f.postID, "post-id", "", "only what belongs to one post")
	flags.BoolVar(&f.archived, "archived", false, "the archived items instead of the others")
}

func (f *inboxChoice) check() error {
	return oneOf("--kind", f.kind, "comment", "mention", "review")
}

// oneOf refuses a value that is not in the list. An empty one is not checked.
func oneOf(flag, value string, choices ...string) error {
	if value == "" || slices.Contains(choices, value) {
		return nil
	}
	return fmt.Errorf("%s must be one of: %s", flag, strings.Join(choices, ", "))
}

func inboxListCommand() *cobra.Command {
	var filters inboxChoice
	var unread bool
	var limit int
	var cursor string
	cmd := &cobra.Command{
		Use: "list", Short: "List what people wrote, the newest first", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := filters.check(); err != nil {
				return err
			}
			if limit < 1 || limit > 100 {
				return errors.New("--limit must be from 1 to 100")
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			ctx, limit := listPages(cmd, limit)
			query := pageQuery(map[string]string{
				"workspace_id": workspaceID, "kind": filters.kind, "account_id": filters.accountID, "platform": filters.platform,
				"publication_id": filters.postID, "cursor": cursor,
			}, limit, 0)
			if filters.archived {
				query.Set("archived", "true")
			}
			if unread {
				query.Set("unread_only", "true")
			}
			raw, _, err := api.Call[struct{}](ctx, client, http.MethodGet, "/engagement", query, nil)
			if err != nil {
				return err
			}
			return writerOf(cfg).JSON(raw)
		},
	}
	filters.addFlags(cmd)
	cmd.Flags().BoolVar(&unread, "unread", false, "only what nobody has read")
	cmd.Flags().IntVar(&limit, "limit", 50, "how many items to list, from 1 to 100")
	cmd.Flags().StringVar(&cursor, "cursor", "", "next_cursor of the page before")
	addAllPagesFlag(cmd)
	return cmd
}

func inboxGetCommand() *cobra.Command {
	return &cobra.Command{
		Use: "get <item-id>", Short: "Show one item", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodGet, "/engagement/"+url.PathEscape(args[0]), url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			return printInbox(cfg, raw)
		},
	}
}

// writeInbox sends an order to the inbox and prints the answer.
func writeInbox(cmd *cobra.Command, path string, body map[string]any) error {
	cfg, client, workspaceID, err := signedInWorkspace(cmd)
	if err != nil {
		return err
	}
	body["workspace_id"] = workspaceID
	raw, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodPost, "/engagement/"+path, nil, body)
	if err != nil {
		return err
	}
	return printInbox(cfg, raw)
}

func inboxRefreshCommand() *cobra.Command {
	return &cobra.Command{
		Use: "refresh", Short: "Ask the networks for new items now", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return writeInbox(cmd, "refresh", map[string]any{}) },
	}
}

func inboxMarkReadCommand() *cobra.Command {
	var filters inboxChoice
	cmd := &cobra.Command{
		Use: "mark-read", Short: "Mark every item that fits as read", Args: cobra.NoArgs,
		Long: "Mark every item that fits the flags as read, on all pages. Without a flag that is the whole inbox of the workspace.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := filters.check(); err != nil {
				return err
			}
			body := map[string]any{}
			for name, value := range map[string]string{"kind": filters.kind, "account_id": filters.accountID, "platform": filters.platform, "publication_id": filters.postID} {
				if value != "" {
					body[name] = value
				}
			}
			if filters.archived {
				body["archived"] = true
			}
			return writeInbox(cmd, "read", body)
		},
	}
	filters.addFlags(cmd)
	return cmd
}

func inboxStateCommand() *cobra.Command {
	var read, archived bool
	cmd := &cobra.Command{
		Use: "state <item-id>...", Short: "Mark items as read or unread, archive them or bring them back", Args: cobra.RangeArgs(1, 100),
		Example: "postmovo inbox state item-1 item-2 --read\npostmovo inbox state item-1 --archived=false",
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"ids": args}
			for name, value := range map[string]bool{"read": read, "archived": archived} {
				if cmd.Flags().Changed(name) {
					body[name] = value
				}
			}
			if len(body) == 1 {
				return errors.New("pass --read or --archived")
			}
			return writeInbox(cmd, "state", body)
		},
	}
	cmd.Flags().BoolVar(&read, "read", false, "mark as read; --read=false marks as unread")
	cmd.Flags().BoolVar(&archived, "archived", false, "archive; --archived=false brings back")
	return cmd
}

func inboxNoteCommand() *cobra.Command {
	return &cobra.Command{
		Use: "note <item-id> <text>", Short: "Write a note about the person behind an item", Args: cobra.ExactArgs(2),
		Long:    "Write a note about the person behind an item. It stands beside everything this person writes on the same account, and only the workspace sees it. An empty text removes it.",
		Example: "postmovo inbox note item-1 \"Asked for the blue one\"\npostmovo inbox note item-1 \"\"",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, _, err := api.Call[struct{}](cmd.Context(), client, http.MethodPut, "/engagement/"+url.PathEscape(args[0])+"/author-note", nil,
				map[string]any{"workspace_id": workspaceID, "note": args[1]})
			if err != nil {
				return err
			}
			return printInbox(cfg, raw)
		},
	}
}

func inboxActCommand() *cobra.Command {
	var action, message, operationID string
	actions := []string{"reply", "comment", "delete_reply", "hide", "unhide", "delete", "like", "unlike"}
	cmd := &cobra.Command{
		Use: "act <item-id>", Short: "Reply to an item, like, hide or delete it on its network", Args: cobra.ExactArgs(1),
		Long: "Reply to an item, like, hide or delete it on its network. --operation-id is a name you choose for this action. Repeat the command with the same name when you do not know whether it worked: it is not done twice.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if action == "" {
				return errors.New("--action is required")
			}
			if err := oneOf("--action", action, actions...); err != nil {
				return err
			}
			if len(operationID) < 1 || len(operationID) > 128 {
				return errors.New("--operation-id must be from 1 to 128 characters long")
			}
			body := map[string]any{"action": action, "client_operation_id": operationID}
			if action == "reply" || action == "comment" {
				if strings.TrimSpace(message) == "" {
					return fmt.Errorf("--message is required for %s", action)
				}
			}
			if message != "" {
				body["message"] = message
			}
			return writeInbox(cmd, url.PathEscape(args[0])+"/actions", body)
		},
	}
	cmd.Flags().StringVar(&action, "action", "reply", "what to do: "+strings.Join(actions, ", "))
	cmd.Flags().StringVar(&message, "message", "", "text of a reply or comment")
	cmd.Flags().StringVar(&operationID, "operation-id", "", "name of this action, so that repeating it is safe")
	_ = cmd.MarkFlagRequired("operation-id")
	return cmd
}
