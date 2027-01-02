package commands

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

type automation struct {
	ID              string   `json:"id"`
	SocialAccountID string   `json:"social_account_id"`
	Kind            string   `json:"kind"`
	Enabled         bool     `json:"enabled"`
	Words           []string `json:"words"`
	Likes           int64    `json:"likes"`
	TargetIDs       []string `json:"target_account_ids"`
	Runs            int64    `json:"runs"`
	Problem         string   `json:"problem"`
}

func (a automation) waitsFor() string {
	switch a.Kind {
	case "post_likes":
		return strconv.FormatInt(a.Likes, 10) + " likes"
	case "new_video":
		return "a video for " + strings.Join(a.TargetIDs, ", ")
	}
	return strings.Join(a.Words, ", ")
}

func automationCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "automation", Short: "Let channels answer comments, follow up on posts and share videos by themselves"}
	cmd.AddCommand(automationListCommand(), automationSaveCommand(),
		workspaceDeleteCommand("delete <id>", "Delete an automation", "automation", "automations", nil))
	return cmd
}

func automationListCommand() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List automations; --json also shows what each channel can do", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			raw, list, err := api.Call[struct {
				Automations []automation `json:"automations"`
			}](cmd.Context(), client, http.MethodGet, "/automations", url.Values{"workspace_id": {workspaceID}}, nil)
			if err != nil {
				return err
			}
			rows := make([][]string, len(list.Automations))
			for index, rule := range list.Automations {
				rows[index] = []string{rule.ID, rule.SocialAccountID, rule.Kind, rule.waitsFor(), yesOrNo(rule.Enabled), strconv.FormatInt(rule.Runs, 10), rule.Problem}
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "ACCOUNT", "KIND", "WAITS FOR", "ON", "ACTED", "PROBLEM"}, rows)
		},
	}
}

func automationSaveCommand() *cobra.Command {
	var id, accountID, kind, message, private string
	var words, targets []string
	var likes int64
	var repost, draft, off bool
	cmd := &cobra.Command{
		Use: "save", Short: "Make an automation, or replace the one named with --id", Args: cobra.NoArgs,
		Example: `  postmovo automation save --account-id <id> --kind comment_words --words link,price --message "It is in our profile, {name}"
  postmovo automation save --account-id <id> --kind post_likes --likes 50 --message "More at example.com"
  postmovo automation save --account-id <id> --kind new_video --to <id>,<id> --draft`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if accountID == "" || kind == "" {
				return errors.New("--account-id and --kind are required")
			}
			if err := oneOf("--kind", kind, "comment_words", "post_likes", "new_video"); err != nil {
				return err
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			method, path := http.MethodPost, "/automations"
			if id != "" {
				method, path = http.MethodPut, workspaceItemPath("automations", id)
			}
			raw, saved, err := api.Call[automation](cmd.Context(), client, method, path, nil, map[string]any{
				"workspace_id": workspaceID, "social_account_id": accountID, "kind": kind, "enabled": !off,
				"words": words, "message": message, "private_message": private, "likes": likes, "repost": repost,
				"target_account_ids": targets, "as_draft": draft,
			})
			if err != nil {
				return err
			}
			return writerOf(cfg).Done(raw, "%s\t%s", saved.ID, saved.Kind)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&id, "id", "", "the automation to replace")
	flags.StringVar(&accountID, "account-id", "", "the account it belongs to")
	flags.StringVar(&kind, "kind", "", "comment_words answers comments, post_likes follows up on a post, new_video brings videos to other accounts")
	flags.StringSliceVar(&words, "words", nil, "comment_words: the words, with commas between them")
	flags.StringVar(&message, "message", "", "the public answer, or the comment under the post")
	flags.StringVar(&private, "private-message", "", "comment_words: a message only who commented gets")
	flags.Int64Var(&likes, "likes", 0, "post_likes: how many likes the post needs")
	flags.BoolVar(&repost, "repost", false, "post_likes: repost the post as well")
	flags.StringSliceVar(&targets, "to", nil, "new_video: the accounts a video goes to, with commas between them")
	flags.BoolVar(&draft, "draft", false, "new_video: keep the posts as drafts")
	flags.BoolVar(&off, "off", false, "keep it without running it")
	return cmd
}
