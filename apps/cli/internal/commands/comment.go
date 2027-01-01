package commands

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

// replyText is the text of a reply, which must not be empty.
func replyText(cmd *cobra.Command, body, file string) (string, error) {
	text, err := textOfFlags(cmd, body, file)
	if err == nil && strings.TrimSpace(text) == "" {
		err = errors.New("the reply is empty: pass --body or --file")
	}
	return text, err
}

func addReplyFlags(cmd *cobra.Command, body, file *string) {
	cmd.Flags().StringVar(body, "body", "", "text of the reply")
	cmd.Flags().StringVar(file, "file", "", "read the text from a file or '-' for stdin")
	cmd.MarkFlagsMutuallyExclusive("body", "file")
}

func postReplyCommand() *cobra.Command {
	var body, file, parentID, at string
	cmd := &cobra.Command{
		Use: "reply <variant-id>", Short: "Reply to your own published post on one network", Args: cobra.ExactArgs(1),
		Long: "Reply to your own published post on one network. `postmovo post view` lists the variant ID of each channel. Networks without replies below a post, such as blogs, refuse it.",
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := replyText(cmd, body, file)
			if err != nil {
				return err
			}
			if isQueueSchedule(at) {
				return errors.New("a reply cannot join the queue: --at needs a time")
			}
			cfg, client, workspaceID, settings, err := signedInFor(cmd)
			if err != nil {
				return err
			}
			when, err := readPostTime(cfg, at, settings.Timezone)
			if err != nil {
				return err
			}
			reply := struct {
				Body        string     `json:"body"`
				ParentID    string     `json:"parent_id,omitempty"`
				RunAt       *time.Time `json:"run_at,omitempty"`
				WorkspaceID string     `json:"workspace_id,omitempty"`
			}{Body: text, ParentID: parentID, RunAt: when.at}
			if when.at != nil {
				// The time was read in the zone of this workspace, so the variant has to be there.
				reply.WorkspaceID = workspaceID
			}
			raw, result, err := postAction(cmd, client, http.MethodPost, "/renditions/"+url.PathEscape(args[0])+"/reply", nil, reply)
			if err != nil {
				return err
			}
			return printAction(cfg, raw, result)
		},
	}
	addReplyFlags(cmd, &body, &file)
	cmd.Flags().StringVar(&parentID, "parent-id", "", "reply to this one instead of the post")
	cmd.Flags().StringVar(&at, "at", "", "time such as \"tomorrow 2pm\" or 2030-01-31T14:00:00Z; now without it")
	return cmd
}

func postCommentsCommand() *cobra.Command {
	return &cobra.Command{
		Use: "comments <variant-id>", Short: "List the comments under a published post", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			type comment struct {
				ID         string `json:"id"`
				AuthorName string `json:"author_name"`
				AuthorID   string `json:"author_id"`
				Text       string `json:"text"`
				Hidden     bool   `json:"hidden"`
				CanReply   bool   `json:"can_reply"`
				CanHide    bool   `json:"can_hide"`
				CanDelete  bool   `json:"can_delete"`
			}
			_, answer, err := api.Call[struct {
				Comments []api.Item[comment] `json:"comments"`
			}](cmd.Context(), client, http.MethodGet, "/renditions/"+url.PathEscape(args[0])+"/comments", nil, nil)
			if err != nil {
				return err
			}
			return showList(cfg, answer.Comments, []string{"ID", "AUTHOR", "HIDDEN", "ACTIONS", "TEXT"}, "", func(item api.Item[comment]) []string {
				found, actions := item.View, []string{}
				for _, action := range []struct {
					name string
					can  bool
				}{{"reply", found.CanReply}, {"hide", found.CanHide}, {"delete", found.CanDelete}} {
					if action.can {
						actions = append(actions, action.name)
					}
				}
				return []string{found.ID, firstGiven(found.AuthorName, found.AuthorID), yesOrNo(found.Hidden), strings.Join(actions, ","), shortText(found.Text, 80)}
			})
		},
	}
}

// commentAction sends an order about a comment.
func commentAction(cmd *cobra.Command, method, commentID, below string, body any) error {
	cfg, client, err := signedInRuntime(cmd)
	if err != nil {
		return err
	}
	raw, result, err := postAction(cmd, client, method, "/comments/"+url.PathEscape(commentID)+below, nil, body)
	if err != nil {
		return err
	}
	return printAction(cfg, raw, result)
}

func postReplyCommentCommand() *cobra.Command {
	var body, file string
	cmd := &cobra.Command{
		Use: "reply-comment <comment-id>", Short: "Reply to a comment", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := replyText(cmd, body, file)
			if err != nil {
				return err
			}
			return commentAction(cmd, http.MethodPost, args[0], "/reply", map[string]string{"body": text})
		},
	}
	addReplyFlags(cmd, &body, &file)
	return cmd
}

func postHideCommentCommand() *cobra.Command {
	return &cobra.Command{
		Use: "hide-comment <comment-id>", Short: "Hide a comment on its network", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return commentAction(cmd, http.MethodPost, args[0], "/hide", nil)
		},
	}
}

func postDeleteCommentCommand() *cobra.Command {
	var confirmed bool
	cmd := &cobra.Command{
		Use: "delete-comment <comment-id>", Short: "Delete a comment from its network for good", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			if !confirmed && !cfg.Yes {
				return errors.New("the comment would be gone from its network for good: add --confirm")
			}
			return commentAction(cmd, http.MethodDelete, args[0], "", nil)
		},
	}
	cmd.Flags().BoolVar(&confirmed, "confirm", false, "delete the comment")
	return cmd
}
