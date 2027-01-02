package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

// maxOverwrites is how often --force tries again when somebody else keeps
// saving the same post.
const maxOverwrites = 5

func postUpdateCommand() *cobra.Command {
	var text textFlags
	var media mediaFlags
	var title, profile, link, accounts, at string
	var randomDelay int
	var force bool
	cmd := &cobra.Command{
		Use: "update <post-id>", Short: "Change a post; what you do not name stays", Args: cobra.ExactArgs(1),
		Long: "Change a post. What you do not name stays, and an empty value clears.\n\n" +
			"--accounts takes the whole new list: channels that stay keep their own texts and settings. --media replaces the files of the first block.",
		Example: "postmovo post update pub_1 --title \"Final launch\" --schedule \"friday 10am\"\npostmovo post update pub_1 --accounts x,bluesky",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !someFlagSet(cmd, "content", "file", "segments-file", "title", "content-profile", "url", "schedule", "accounts", "random-delay", "media", "media-alt") {
				return errors.New("pass a flag to change; an empty value clears")
			}
			content, blocks, err := text.read(cmd)
			if err != nil {
				return err
			}
			if err := oneOf("--content-profile", profile, contentProfiles...); err != nil {
				return err
			}
			cfg, client, post, settings, err := signedInForPost(cmd, args[0])
			if err != nil {
				return err
			}
			if isQueueSchedule(at) && post.Status == "draft" {
				return fmt.Errorf("this post is a draft: add it to the queue with `postmovo post queue %s`", args[0])
			}
			when, err := readPostTime(cfg, at, settings.Timezone)
			if err != nil {
				return err
			}
			change := postChange{content: content, blocks: blocks, fields: map[string]any{}}
			change.newText = someFlagSet(cmd, "content", "file", "segments-file")
			for flag, field := range map[string]struct {
				name  string
				value any
			}{"title": {"title", title}, "content-profile": {"content_profile", profile}, "url": {"source_url", link}, "random-delay": {"random_delay_minutes", randomDelay}} {
				if cmd.Flags().Changed(flag) {
					change.fields[field.name] = field.value
				}
			}
			switch {
			case when.at != nil:
				change.fields["scheduled_at"] = when.at
			case cmd.Flags().Changed("schedule") && !when.queue:
				change.fields["clear_schedule"] = true
			}
			if cmd.Flags().Changed("accounts") {
				ids, _, err := channelsNamed(cmd, client, post.WorkspaceID, commaParts(accounts))
				if err != nil {
					return err
				}
				change.accounts = append([]string{}, ids...)
			}
			if someFlagSet(cmd, "media", "media-alt") {
				if change.media, err = media.prepare(cmd, client, post.WorkspaceID); err != nil {
					return err
				}
				change.newMedia = true
				if len(blocks) > 0 {
					if err := addToFirstBlock(blocks, change.media); err != nil {
						return err
					}
				}
			}
			if post, err = savePost(cmd, client, post, change, force); err != nil {
				return err
			}
			if when.queue {
				raw, queued, err := giveQueueTimes(cmd, client, post)
				if err != nil {
					return err
				}
				return printQueueTimes(cfg, raw, queued)
			}
			return printPostRow(cfg, post)
		},
	}
	text.add(cmd)
	media.add(cmd)
	addPlanFlags(cmd, &accounts, &at, &randomDelay)
	cmd.Flags().StringVar(&title, "title", "", "title of the post")
	cmd.Flags().StringVar(&profile, "content-profile", "", "kind of post: "+strings.Join(contentProfiles, ", "))
	cmd.Flags().StringVar(&link, "url", "", "link to share")
	cmd.Flags().BoolVar(&force, "force", false, "save also when somebody changed the post at the same time")
	return cmd
}

// postChange is what a person wants to be different in a post.
type postChange struct {
	newText  bool
	content  string
	blocks   []api.SegmentInput // the text, when it came in blocks
	newMedia bool
	media    []api.MediaInput
	accounts []string // nil when the channels stay
	fields   map[string]any
}

func savePost(cmd *cobra.Command, client *api.Client, post *api.Publication, change postChange, force bool) (*api.Publication, error) {
	for attempt := 1; ; attempt++ {
		body := change.over(post)
		if len(body) == 0 {
			return post, nil
		}
		body["expected_revision"] = post.Revision
		_, saved, err := api.Call[api.Publication](cmd.Context(), client, http.MethodPut, api.PublicationPath(post.ID), nil, body)
		var answer *api.Error
		if err == nil || !force || attempt == maxOverwrites || !errors.As(err, &answer) || answer.StatusCode != http.StatusConflict {
			return saved, err
		}
		if post, err = client.ReadPublication(cmd.Context(), post.ID); err != nil {
			return nil, err
		}
	}
}

// over is the request that makes the change in this state of the post.
func (c postChange) over(post *api.Publication) map[string]any {
	body := map[string]any{}
	for name, value := range c.fields {
		body[name] = value
	}
	if c.newText {
		body["source_text"] = c.content
		// A title that somebody wrote stays. One that was made from the text
		// follows it.
		if _, named := body["title"]; !named && (post.Title == openingLine(post.SourceText) || post.Title == untitledPost) {
			body["title"] = firstGiven(openingLine(c.content), untitledPost)
		}
	}
	switch {
	case len(c.blocks) > 0:
		body["segments"] = c.blocks
	case c.newMedia, c.newText && len(post.Segments) > 1:
		blocks := c.firstBlockChanged(post)
		body["segments"] = blocks
		if c.newText {
			body["source_text"] = joinedText(blocks)
		}
	}
	if c.accounts != nil {
		_, moved := c.fields["scheduled_at"]
		_, unplanned := c.fields["clear_schedule"]
		versions := []api.NewRendition{}
		for _, accountID := range c.accounts {
			before := len(versions)
			for _, version := range post.Renditions {
				if version.SocialAccountID == accountID {
					kept := authoredVersion(version, post)
					if moved || unplanned {
						kept.ScheduleOverride = "" // A new time of the post holds for every channel.
					}
					versions = append(versions, kept)
				}
			}
			if len(versions) == before {
				versions = append(versions, api.NewRendition{SocialAccountID: accountID})
			}
		}
		body["renditions"] = versions
	}
	return body
}

// firstBlockChanged writes all blocks of a post again, the first one with the
// new text and files.
func (c postChange) firstBlockChanged(post *api.Publication) []api.SegmentInput {
	blocks := make([]api.SegmentInput, len(post.Segments))
	for i, block := range post.Segments {
		blocks[i] = api.SegmentInput{
			ID: block.ID, Body: block.Body, Title: block.Title, Description: block.Description, URL: block.URL,
			Settings: notNull(block.Settings), Media: authoredMedia(block.Media),
		}
	}
	if len(blocks) == 0 {
		blocks = []api.SegmentInput{{Body: post.SourceText}}
	}
	if c.newText {
		blocks[0].Body, blocks[0].Settings = c.content, withoutMentions(blocks[0].Settings)
	}
	if c.newMedia {
		blocks[0].Media = c.media
	}
	return blocks
}

// withoutMentions drops the places of the mentions, which belong to the old text.
func withoutMentions(settings json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(settings, &fields) != nil || fields["mentions"] == nil {
		return settings
	}
	if delete(fields, "mentions"); len(fields) == 0 {
		return nil
	}
	rest, _ := json.Marshal(fields)
	return rest
}

func notNull(value json.RawMessage) json.RawMessage {
	if string(value) == "null" {
		return nil
	}
	return value
}

// authoredMedia is the files without the cards that the server drew itself.
func authoredMedia(files []api.MediaFile) []api.MediaInput {
	media := []api.MediaInput{}
	for _, file := range files {
		if file.Role != "text_card" {
			media = append(media, api.MediaInput{MediaID: file.ID, Role: file.Role, AltText: file.AltText, Settings: notNull(file.Settings), ThumbnailTimestampMS: file.ThumbnailTimestampMS})
		}
	}
	return media
}

// authoredVersion is everything the author decided about one channel. What the
// version takes from the post is left out, so that it goes on following it.
func authoredVersion(version api.Rendition, post *api.Publication) api.NewRendition {
	input := api.NewRendition{
		SocialAccountID: version.SocialAccountID, TargetKey: version.TargetKey, Profile: version.Profile, OutputProfile: version.OutputProfile,
		FormatLocked: &version.FormatLocked, ScheduleOverride: version.ScheduleOverride,
	}
	if settings := notNull(version.Settings); len(settings) > 0 {
		input.Settings = settings
	}
	joined := len(version.Segments) == 1 && len(post.Segments) > 1
	for _, block := range version.Segments {
		part := api.NewRenditionPart{
			PublicationSegmentID: block.PublicationSegmentID, BodyOverride: block.BodyOverride, TitleOverride: block.TitleOverride,
			DescriptionOverride: block.DescriptionOverride, URLOverride: block.URLOverride,
			Settings: notNull(block.Settings), SourceOverrides: notNull(block.SourceOverrides), MediaInherited: &block.MediaInherited,
		}
		if part.BodyOverride == nil && len(part.SourceOverrides) == 0 && !joined {
			part.BodyOverride = unmarkedText(block, post)
		}
		if !block.MediaInherited {
			media := authoredMedia(block.Media)
			part.Media = &media
		}
		input.Segments = append(input.Segments, part)
	}
	return input
}

// unmarkedText finds a text that an older post has for one channel without
// saying that it is an override. The text of a poll or a link card differs from
// the post because the server writes it, so it is none.
func unmarkedText(block api.RenditionPart, post *api.Publication) *string {
	for _, source := range post.Segments {
		if source.ID != block.PublicationSegmentID {
			continue
		}
		var settings map[string]json.RawMessage
		_ = json.Unmarshal(source.Settings, &settings)
		if settings["poll"] != nil || settings["link"] != nil || sameWords(source.Body, block.Body) {
			return nil
		}
	}
	return &block.Body
}

func sameWords(one, other string) bool {
	return strings.Join(strings.Fields(one), " ") == strings.Join(strings.Fields(other), " ")
}
