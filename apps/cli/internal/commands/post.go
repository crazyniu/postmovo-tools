package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/accountpicker"
	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
	"github.com/postmovo/postmovo/apps/cli/internal/output"
	"github.com/postmovo/postmovo/apps/cli/internal/schedule"
)

func postCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "post", Short: "Write, plan, publish and follow posts"}
	cmd.AddCommand(
		postCreateCommand(), postImportCommand(), postListCommand(), postViewCommand(), postUpdateCommand(), postDeleteCommand(), postValidateCommand(),
		postScheduleCommand(), postQueueCommand(), postRescheduleCommand(), postWaitCommand(),
		postActionCommand("cancel", "Stop a scheduled post; it becomes a draft again"), postActionCommand("publish-now", "Publish a post now"), postRetryCommand(),
		postVariantsCommand(), postDeleteVariantCommand(), postEventsCommand(), postUnpublishCommand(), postEditPublishedCommand(), postPinCommand(true), postPinCommand(false),
		postReplyCommand(), postCommentsCommand(), postReplyCommentCommand(), postHideCommentCommand(), postDeleteCommentCommand(),
	)
	return cmd
}

// postAction sends an order about a post, which names the state it was given for.
func postAction(cmd *cobra.Command, client *api.Client, method, path string, query url.Values, body any) (json.RawMessage, *api.ActionResult, error) {
	return api.Call[api.ActionResult](cmd.Context(), client, method, path, query, body)
}

func printAction(cfg *config.Settings, raw json.RawMessage, result *api.ActionResult) error {
	return writerOf(cfg).Done(raw, "%s", strings.TrimSpace(firstGiven(result.Message, "Done.")+"\t"+result.JobID))
}

func postListCommand() *cobra.Command {
	var status, profile, search, network, accounts, tags, from, before string
	var limit, offset int
	cmd := &cobra.Command{
		Use: "list", Short: "List posts", Args: cobra.NoArgs,
		Example: "postmovo post list --status scheduled --from 2027-01-01 --before 2027-02-01",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, client, workspaceID, settings, err := signedInFor(cmd)
			if err != nil {
				return err
			}
			filters := map[string]string{"workspace_id": workspaceID, "status": status, "content_profile": profile, "search": search, "platform": accountpicker.Network(network)}
			for _, bound := range []struct{ flag, text, name string }{{"--from", from, "calendar_from"}, {"--before", before, "calendar_before"}} {
				if filters[bound.name], err = momentOf(bound.flag, bound.text, settings.Timezone); err != nil {
					return err
				}
			}
			accountIDs, _, err := channelsNamed(cmd, client, workspaceID, commaParts(accounts))
			if err != nil {
				return err
			}
			tagIDs, err := resolveTags(cmd, client, workspaceID, commaParts(tags))
			if err != nil {
				return err
			}
			filters["account_ids"], filters["tag_ids"] = strings.Join(accountIDs, ","), strings.Join(tagIDs, ",")
			ctx, limit := listPages(cmd, limit)
			_, posts, err := api.Call[[]*api.Publication](ctx, client, http.MethodGet, "/publications", pageQuery(filters, limit, offset), nil)
			if err != nil {
				return err
			}
			return showList(cfg, *posts, []string{"ID", "STATUS", "SCHEDULED", "CONTENT", "ACCOUNTS"}, "", func(post *api.Publication) []string {
				return []string{post.ID, post.Status, post.ScheduledAt, shortText(firstGiven(post.SourceText, post.Title), 80), strconv.Itoa(len(post.Renditions))}
			})
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "only posts in one state, such as draft, scheduled, published or failed")
	cmd.Flags().StringVar(&profile, "content-profile", "", "only one kind of post")
	cmd.Flags().StringVar(&search, "search", "", "words in the title or the text")
	cmd.Flags().StringVar(&network, "platform", "", "only posts for one network")
	cmd.Flags().StringVar(&accounts, "accounts", "", "only posts for these accounts, separated by commas")
	cmd.Flags().StringVar(&tags, "tags", "", "only posts with one of these tags, by name or ID, separated by commas")
	cmd.Flags().StringVar(&from, "from", "", "only posts from this day on, such as 2027-01-31, or from an RFC 3339 time on")
	cmd.Flags().StringVar(&before, "before", "", "only posts before this day or time")
	cmd.Flags().IntVar(&limit, "limit", 0, "how many posts to list")
	cmd.Flags().IntVar(&offset, "offset", 0, "how many posts to skip")
	addAllPagesFlag(cmd)
	return cmd
}

// momentOf reads a day on the clock of a zone, or a timestamp.
func momentOf(flag, text, timezone string) (string, error) {
	if text == "" {
		return "", nil
	}
	if _, err := time.Parse(time.RFC3339, text); err == nil {
		return text, nil
	}
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return "", fmt.Errorf("%s must be a day such as 2027-01-31 or an RFC 3339 time, not %q", flag, text)
	}
	start, err := schedule.StartOfDay(day, schedule.MustZone(timezone))
	if err != nil {
		return "", fmt.Errorf("%s: %w", flag, err)
	}
	return start.Format(time.RFC3339), nil
}

func postViewCommand() *cobra.Command {
	return &cobra.Command{
		Use: "view <post-id>", Short: "Show a post and how each channel is doing", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			post, err := client.ReadPublication(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return showPost(cfg, post)
		},
	}
}

func showPost(cfg *config.Settings, post *api.Publication) error {
	p := writerOf(cfg)
	if cfg.AsJSON {
		return p.JSON(post)
	}
	for _, field := range [][2]string{
		{"ID", post.ID}, {"Title", post.Title}, {"Status", post.Status}, {"Scheduled", post.ScheduledAt}, {"Kind", post.Profile},
		{"Media", strconv.Itoa(len(post.Media))}, {"Text", post.SourceText},
	} {
		p.Line("%-10s %s", field[0], orDash(output.Line(field[1])))
	}
	if len(post.Renditions) == 0 {
		return nil
	}
	rows := make([][]string, len(post.Renditions))
	for i, version := range post.Renditions {
		rows[i] = []string{version.ID, firstGiven(version.Account.Username, version.SocialAccountID), version.Platform, version.Status, version.ExternalURL, renditionNote(version)}
	}
	p.Line("")
	p.Rows([]string{"VARIANT", "ACCOUNT", "PLATFORM", "STATUS", "LINK", "NOTE"}, rows)
	return nil
}

// renditionNote says what a state alone does not: why a channel waits or failed.
func renditionNote(version api.Rendition) string {
	switch {
	case version.AwaitingApproval:
		return "waits for approval in PostMovo"
	case version.ErrorMessage != "" && version.ErrorRetryAt != "":
		return version.ErrorMessage + " (next try " + version.ErrorRetryAt + ")"
	case version.ErrorMessage != "":
		return version.ErrorMessage
	case version.DeliveryMode == "reminder":
		return "you post it yourself after a reminder"
	default:
		return version.ErrorCode
	}
}

func postDeleteCommand() *cobra.Command {
	var confirmed bool
	cmd := &cobra.Command{
		Use: "delete <post-id>", Short: "Delete a post from PostMovo", Args: cobra.ExactArgs(1),
		Long: "Delete a post from PostMovo. What is published stays on the networks; take it off with `postmovo post unpublish` first.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			cfg.Yes = cfg.Yes || confirmed
			if err := askYes(cfg, fmt.Sprintf("Delete post %s?", args[0])); err != nil {
				return err
			}
			query, err := deletionOf(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if _, _, err := postAction(cmd, client, http.MethodDelete, api.PublicationPath(args[0]), query, nil); err != nil {
				return err
			}
			return writerOf(cfg).Done(map[string]string{"id": args[0], "status": "deleted"}, "Deleted post %s.", args[0])
		},
	}
	cmd.Flags().BoolVar(&confirmed, "confirm", false, "delete without a question")
	return cmd
}

// deletionOf is what the server wants to hear with a deletion: the yes of the
// person and the state it was given for.
func deletionOf(ctx context.Context, client *api.Client, postID string) (url.Values, error) {
	post, err := client.ReadPublication(ctx, postID)
	if err != nil {
		return nil, err
	}
	return url.Values{"confirm": {"true"}, "expected_revision": {strconv.Itoa(post.Revision)}}, nil
}

func postValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use: "validate <post-id>", Short: "Check a post against the rules of its networks", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			raw, result, err := api.Call[struct {
				Valid  bool `json:"valid"`
				Issues []struct {
					Severity string `json:"severity"`
					Code     string `json:"code"`
					Message  string `json:"message"`
				} `json:"issues"`
			}](cmd.Context(), client, http.MethodPost, api.PublicationPath(args[0], "validate"), nil, nil)
			if err != nil {
				return err
			}
			p := writerOf(cfg)
			if cfg.AsJSON {
				return p.JSON(raw)
			}
			p.Line("Valid: %s", yesOrNo(result.Valid))
			if len(result.Issues) > 0 {
				rows := make([][]string, len(result.Issues))
				for i, issue := range result.Issues {
					rows[i] = []string{issue.Severity, issue.Code, issue.Message}
				}
				p.Rows([]string{"SEVERITY", "CODE", "MESSAGE"}, rows)
			}
			return nil
		},
	}
}

func postScheduleCommand() *cobra.Command {
	var at string
	cmd := &cobra.Command{
		Use: "schedule <post-id>", Short: "Schedule a post for one time on all its channels", Args: cobra.ExactArgs(1),
		Example: "postmovo post schedule pub_1 --at \"tomorrow 9am\"\npostmovo post schedule pub_1 --at next-slot",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(at) == "" {
				return errors.New("--at is required")
			}
			cfg, client, post, settings, err := signedInForPost(cmd, args[0])
			if err != nil {
				return err
			}
			when, err := readTimeFor(cfg, at, settings.Timezone)
			if err != nil {
				return err
			}
			if when.queue {
				raw, queued, err := giveQueueTimes(cmd, client, post)
				if err != nil {
					return err
				}
				return printQueueTimes(cfg, raw, queued)
			}
			_, saved, err := api.Call[api.Publication](cmd.Context(), client, http.MethodPut, api.PublicationPath(args[0]), nil, map[string]any{"expected_revision": post.Revision, "scheduled_at": when.at})
			if err != nil {
				return err
			}
			raw, result, err := postAction(cmd, client, http.MethodPost, api.PublicationPath(args[0], "schedule"), nil, revisionOf(saved))
			if err != nil {
				return fmt.Errorf("the time was saved, but the post is not scheduled: %w", err)
			}
			return printAction(cfg, raw, result)
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "time such as \"tomorrow 2pm\" or 2030-01-31T14:00:00Z, or next-slot for the queue")
	return cmd
}

// readTimeFor reads the time of a command that is of no use without one.
func readTimeFor(cfg *config.Settings, text, timezone string) (postTime, error) {
	when, err := readPostTime(cfg, text, timezone)
	if err == nil && when.at == nil && !when.queue {
		err = fmt.Errorf("--at needs a time, not %q", text)
	}
	return when, err
}

func revisionOf(post *api.Publication) map[string]int {
	return map[string]int{"expected_revision": post.Revision}
}

func postRescheduleCommand() *cobra.Command {
	var at string
	cmd := &cobra.Command{
		Use: "reschedule <post-id> <account>...", Short: "Move some channels of a post to another time", Args: cobra.MinimumNArgs(2),
		Long: "Move some channels of a scheduled post to another time. Its other channels keep theirs.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if slices.ContainsFunc(args[1:], func(name string) bool { return strings.TrimSpace(name) == "" }) {
				return errAccountRequired
			}
			cfg, client, post, settings, err := signedInForPost(cmd, args[0])
			if err != nil {
				return err
			}
			when, err := readTimeFor(cfg, at, settings.Timezone)
			if err != nil {
				return err
			}
			accountIDs, _, err := channelsNamed(cmd, client, post.WorkspaceID, args[1:])
			if err != nil {
				return err
			}
			versions, err := waitingVersions(post, accountIDs)
			if err != nil {
				return err
			}
			if when.queue {
				moved, err := moveToQueueTimes(cmd, client, post, versions)
				if err != nil {
					return err
				}
				return printQueueTimes(cfg, moved, moved)
			}
			_, moved, err := reschedule(cmd, client, post.ID, post.Revision, versions, when.at.UTC().Format(time.RFC3339))
			if err != nil {
				return err
			}
			return showPost(cfg, moved)
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "time such as \"tomorrow 2pm\" or 2030-01-31T14:00:00Z, or next-slot for the queue")
	_ = cmd.MarkFlagRequired("at")
	return cmd
}

// waits says that a version has not been sent to its network yet.
func waits(version api.Rendition) bool {
	return !slices.Contains([]string{"published", "publishing", "failed"}, version.Status)
}

// waitingVersions finds what the named accounts still have to send of a post. One
// account can have several versions, such as one for each of its boards.
func waitingVersions(post *api.Publication, accountIDs []string) ([]api.Rendition, error) {
	var found []api.Rendition
	for _, accountID := range accountIDs {
		known, before := false, len(found)
		for _, version := range post.Renditions {
			if version.SocialAccountID != accountID {
				continue
			}
			if known = true; waits(version) {
				found = append(found, version)
			}
		}
		if !known {
			return nil, fmt.Errorf("post %s has no variant for account %s", post.ID, accountID)
		}
		if len(found) == before {
			return nil, fmt.Errorf("post %s does not wait on account %s any more", post.ID, accountID)
		}
	}
	return found, nil
}

// reschedule moves some versions of a post to one time.
func reschedule(cmd *cobra.Command, client *api.Client, postID string, revision int, versions []api.Rendition, at string) (json.RawMessage, *api.Publication, error) {
	others := make([]string, 0, len(versions)-1)
	for _, version := range versions[1:] {
		others = append(others, version.ID)
	}
	return api.Call[api.Publication](cmd.Context(), client, http.MethodPost, api.PublicationPath(postID, "variants", versions[0].ID, "reschedule"), nil, map[string]any{
		"expected_revision": revision, "scheduled_at": at, "other_variant_ids": others,
	})
}

func postActionCommand(action, short string) *cobra.Command {
	return &cobra.Command{
		Use: action + " <post-id>", Short: short, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			post, err := client.ReadPublication(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			raw, result, err := postAction(cmd, client, http.MethodPost, api.PublicationPath(args[0], action), nil, revisionOf(post))
			if err != nil {
				return err
			}
			return printAction(cfg, raw, result)
		},
	}
}

func postRetryCommand() *cobra.Command {
	return &cobra.Command{
		Use: "retry <post-id> <account>", Short: "Publish a post again on a channel where it failed", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			accountID, err := accountOrID(cmd, cfg, client, args[1])
			if err != nil {
				return err
			}
			raw, result, err := postAction(cmd, client, http.MethodPost, api.PublicationPath(args[0], "renditions", accountID, "retry"), nil, nil)
			if err != nil {
				return err
			}
			return printAction(cfg, raw, result)
		},
	}
}

func postVariantsCommand() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use: "variants <post-id>", Short: "Replace the versions of a post with those of a file", Args: cobra.ExactArgs(1),
		Long: "Replace the versions of a post with those of a file: a JSON array with an object for each channel, as the API reference describes it under renditions. A channel that is not in the file is taken off the post.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return errors.New("--file is required")
			}
			// They are sent as they were written: null, empty and left out differ.
			versions, err := readJSONList(cmd, file, "version", &[]api.NewRendition{})
			if err != nil {
				return err
			}
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			post, err := client.ReadPublication(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			_, updated, err := api.Call[api.Publication](cmd.Context(), client, http.MethodPut, api.PublicationPath(args[0]), nil, map[string]any{"expected_revision": post.Revision, "renditions": versions})
			if err != nil {
				return err
			}
			return showPost(cfg, updated)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "JSON file with an array of versions, or '-' for stdin")
	return cmd
}

func postDeleteVariantCommand() *cobra.Command {
	var confirmed bool
	cmd := &cobra.Command{
		Use: "delete-variant <post-id> <account>", Short: "Take a channel off a post, with the text and settings it had", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			if !confirmed && !cfg.Yes {
				return errors.New("the text and settings of this channel would be lost: add --confirm")
			}
			accountID, err := accountOrID(cmd, cfg, client, args[1])
			if err != nil {
				return err
			}
			query, err := deletionOf(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			raw, result, err := postAction(cmd, client, http.MethodDelete, api.PublicationPath(args[0], "renditions", accountID), query, nil)
			if err != nil {
				return err
			}
			return printAction(cfg, raw, result)
		},
	}
	cmd.Flags().BoolVar(&confirmed, "confirm", false, "delete the text and settings of this channel")
	return cmd
}

func postEventsCommand() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use: "events <post-id>", Short: "List what happened to a post, the newest first", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := signedInRuntime(cmd)
			if err != nil {
				return err
			}
			type event struct {
				CreatedAt   string `json:"created_at"`
				Type        string `json:"type"`
				Status      string `json:"status"`
				RenditionID string `json:"rendition_id"`
				Summary     string `json:"summary"`
				Error       struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			_, events, err := api.Call[[]api.Item[event]](cmd.Context(), client, http.MethodGet, api.PublicationPath(args[0], "events"), pageQuery(nil, limit, 0), nil)
			if err != nil {
				return err
			}
			return showList(cfg, *events, []string{"CREATED", "TYPE", "STATUS", "VARIANT", "MESSAGE"}, "", func(item api.Item[event]) []string {
				return []string{item.View.CreatedAt, item.View.Type, item.View.Status, item.View.RenditionID, firstGiven(item.View.Error.Message, item.View.Summary)}
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "how many events to list")
	return cmd
}
