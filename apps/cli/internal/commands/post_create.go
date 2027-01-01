package commands

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

const untitledPost = "Untitled post"

var contentProfiles = []string{"short_text", "thread", "link_share", "image_post", "carousel", "story", "short_video", "long_video"}

// planFlags say where and when a new post goes out.
type planFlags struct {
	accounts, at, requestID string
	randomDelay             int
}

func (f *planFlags) add(cmd *cobra.Command) {
	addPlanFlags(cmd, &f.accounts, &f.at, &f.randomDelay)
	cmd.Flags().StringVar(&f.requestID, "request-id", "", "name of this request, so that repeating it makes no second post")
}

func addPlanFlags(cmd *cobra.Command, accounts, at *string, randomDelay *int) {
	cmd.Flags().StringVar(accounts, "accounts", "", "accounts to publish to, separated by commas; see \"postmovo account --help\"")
	cmd.Flags().StringVar(at, "schedule", "", "time such as \"tomorrow 2pm\" or 2030-01-31T14:00:00Z, next-slot for the queue, or draft")
	cmd.Flags().IntVar(randomDelay, "random-delay", 0, "publish up to so many minutes earlier or later, from 0 to 60")
}

// newPost is a post that is about to be made.
type newPost struct {
	cmd         *cobra.Command
	cfg         *config.Settings
	client      *api.Client
	workspaceID string
	accounts    []api.SocialAccount
	when        postTime
	requestID   string
	input       api.NewPublication
}

// prepare finds the accounts and the time, and refuses what cannot be planned
// before anything is written.
func (f *planFlags) prepare(cmd *cobra.Command) (*newPost, error) {
	cfg, client, workspaceID, settings, err := signedInFor(cmd)
	if err != nil {
		return nil, err
	}
	post := &newPost{cmd: cmd, cfg: cfg, client: client, workspaceID: workspaceID, requestID: cmp.Or(f.requestID, newRequestID())}
	if _, post.accounts, err = channelsNamed(cmd, client, workspaceID, commaParts(f.accounts)); err != nil {
		return nil, err
	}
	if isQueueSchedule(f.at) && len(post.accounts) == 0 {
		return nil, errQueueNeedsAccount
	}
	if post.when, err = readPostTime(cfg, f.at, settings.Timezone); err != nil {
		return nil, err
	}
	post.input = api.NewPublication{WorkspaceID: workspaceID, ScheduledAt: post.when.at}
	if cmd.Flags().Changed("random-delay") {
		post.input.RandomDelayMinutes = &f.randomDelay
	}
	return post, nil
}

// create makes the post and plans it.
func (p *newPost) create() (*api.Publication, error) {
	ctx := api.WithRequestKey(p.cmd.Context(), p.requestID)
	created, err := p.client.AddPublication(ctx, p.input)
	if err != nil {
		return nil, createError(p.requestID, err)
	}
	return p.when.plan(ctx, p.cmd, p.client, created)
}

func printPostRow(cfg *config.Settings, post *api.Publication) error {
	return writerOf(cfg).ResultRows(post, []string{"ID", "STATUS", "SCHEDULED", "ACCOUNTS", "MEDIA"}, [][]string{{
		post.ID, post.Status, post.ScheduledAt, strconv.Itoa(len(post.Renditions)), strconv.Itoa(len(post.Media)),
	}})
}

func postCreateCommand() *cobra.Command {
	var plan planFlags
	var text textFlags
	var media mediaFlags
	var form postForm
	cmd := &cobra.Command{
		Use: "create", Short: "Write a post, and schedule it if you like", Args: cobra.NoArgs,
		Long: "Write a post. Without --schedule it stays a draft.\n\n" +
			"With --content-profile and the flags for titles, links and films, every network gets the text and settings its kind of post needs.",
		Example: "postmovo post create --content \"Launch note\" --accounts x,linkedin --schedule \"tomorrow 2pm\"\n" +
			"postmovo post create --content \"New photo\" --media photo.jpg --media-alt \"A red kite over the sea\" --accounts instagram --schedule next-slot\n" +
			"postmovo post create --content-profile short_video --media clip.mp4 --video-title \"Kites\" --caption \"Look up\" --accounts youtube,tiktok",
		RunE: func(cmd *cobra.Command, _ []string) error {
			content, blocks, err := text.read(cmd)
			if err != nil {
				return err
			}
			if err := oneOf("--content-profile", form.profile, contentProfiles...); err != nil {
				return err
			}
			if firstGiven(content, form.title, form.url, form.description, form.caption, form.videoTitle, form.videoDescription) == "" && len(media.files) == 0 && len(blocks) == 0 {
				return errors.New("the post is empty: pass --content, --file, --segments-file or --media")
			}
			post, err := plan.prepare(cmd)
			if err != nil {
				return err
			}
			files, err := media.prepare(cmd, post.client, post.workspaceID)
			if err != nil {
				return err
			}
			if someFlagSet(cmd, formFlags...) {
				form.fill(&post.input, content, blocks, post.accounts)
				for i := range files {
					files[i].Role = "attachment"
				}
			} else {
				fillPlain(&post.input, content, blocks, post.accounts)
			}
			if len(blocks) == 0 {
				post.input.Media = files
			} else if err := addToFirstBlock(blocks, files); err != nil {
				return err
			}
			created, err := post.create()
			if err != nil {
				return err
			}
			return printPostRow(post.cfg, created)
		},
	}
	text.add(cmd)
	media.add(cmd)
	plan.add(cmd)
	form.add(cmd)
	return cmd
}

// fillPlain writes a post whose networks all take the same text.
func fillPlain(input *api.NewPublication, content string, blocks []api.SegmentInput, accounts []api.SocialAccount) {
	input.SourceText, input.Segments = content, blocks
	input.Title = firstGiven(openingLine(content), untitledPost)
	input.Intent, input.CreationPreset, input.ContentProfile = "post", "post", "short_text"
	if len(blocks) > 1 {
		input.Intent, input.CreationPreset, input.ContentProfile = "thread", "thread", "thread"
	}
	for _, account := range accounts {
		input.SocialAccountIDs = append(input.SocialAccountIDs, account.ID)
	}
}

// postForm are the flags with which each network gets a text of its own.
type postForm struct {
	profile, title, url, description, caption, videoTitle, videoDescription string
	privacy, tiktokMethod, tiktokPrivacy                                    string
}

var formFlags = []string{"content-profile", "title", "url", "description", "caption", "video-title", "video-description", "privacy", "tiktok-method", "tiktok-privacy"}

func (f *postForm) add(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.profile, "content-profile", "", "kind of post: "+strings.Join(contentProfiles, ", "))
	flags.StringVar(&f.title, "title", "", "title of the post")
	flags.StringVar(&f.url, "url", "", "link to share")
	flags.StringVar(&f.description, "description", "", "description of the link or film")
	flags.StringVar(&f.caption, "caption", "", "text beside pictures and films")
	flags.StringVar(&f.videoTitle, "video-title", "", "title of a film")
	flags.StringVar(&f.videoDescription, "video-description", "", "description of a film")
	flags.StringVar(&f.privacy, "privacy", "", "who sees a film on YouTube: private, unlisted or public; private without this flag")
	flags.StringVar(&f.tiktokMethod, "tiktok-method", "DIRECT_POST", "how TikTok gets the post: DIRECT_POST or MEDIA_UPLOAD")
	flags.StringVar(&f.tiktokPrivacy, "tiktok-privacy", "SELF_ONLY", "who sees the post on TikTok, as \"postmovo account options\" lists it")
}

func (f *postForm) isFilm() bool { return f.profile == "short_video" || f.profile == "long_video" }

// showsMedia are the kinds of posts whose text stands beside pictures or films.
func (f *postForm) showsMedia() bool {
	return f.isFilm() || slices.Contains([]string{"image_post", "carousel", "story"}, f.profile)
}

// fill writes a post with one version for each account.
func (f *postForm) fill(input *api.NewPublication, content string, blocks []api.SegmentInput, accounts []api.SocialAccount) {
	if f.profile == "" {
		f.profile = "short_text"
		if len(blocks) > 1 {
			f.profile = "thread"
		}
	}
	input.Intent = cmp.Or(map[string]string{"thread": "thread", "story": "story", "short_video": "short_video", "long_video": "video"}[f.profile], "post")
	input.CreationPreset, input.ContentProfile, input.SourceURL, input.Segments = input.Intent, f.profile, f.url, blocks
	input.Metadata = map[string]any{"created_from": "cli"}
	switch {
	case len(blocks) > 0:
		input.SourceText = content
	case f.showsMedia():
		input.SourceText = firstGiven(f.videoDescription, f.description, f.caption, content, f.videoTitle, f.title)
	default:
		input.SourceText = firstGiven(content, f.description, f.caption, f.title)
	}
	input.Title = firstGiven(f.title, openingLine(input.SourceText), untitledPost)
	if f.isFilm() {
		input.Title = firstGiven(f.title, f.videoTitle, input.Title)
	}
	for _, account := range accounts {
		version := f.version(account.Platform, content)
		version.SocialAccountID, version.Profile = account.ID, f.profile
		if len(blocks) > 0 {
			version.Body, version.Description, version.Title = "", "", firstGiven(f.videoTitle, f.title)
		}
		input.Renditions = append(input.Renditions, version)
	}
}

func (f *postForm) version(network, content string) api.NewRendition {
	version, settings := api.NewRendition{Title: firstGiven(f.videoTitle, f.title)}, map[string]any{}
	set := func(values map[string]string) {
		for key, value := range values {
			if value != "" {
				settings[key] = value
			}
		}
	}
	switch {
	case f.profile == "link_share":
		version.Body = firstGiven(content, f.caption, f.description)
		if f.url != "" && network == "bluesky" {
			set(map[string]string{"link_url": f.url, "link_title": f.title, "link_description": f.description})
		} else {
			set(map[string]string{"url": f.url})
		}
	case f.showsMedia():
		version.Body = firstGiven(f.caption, content, f.description)
	default:
		version.Body = content
	}
	switch {
	case f.isFilm() && (network == "youtube" || network == "peertube"):
		version.Title = firstGiven(f.videoTitle, f.title, openingLine(firstGiven(f.videoDescription, f.description, content)), "Untitled video")
		version.Body = firstGiven(f.videoDescription, f.description, content, f.caption)
		version.Description = version.Body
		set(map[string]string{"title": version.Title, "description": version.Description})
		if network == "youtube" {
			settings["privacy"] = cmp.Or(f.privacy, "private")
		}
	case network == "tiktok" && (f.profile == "short_video" || f.profile == "carousel"):
		set(map[string]string{"content_posting_method": f.tiktokMethod, "privacy_level": f.tiktokPrivacy})
	}
	if len(settings) > 0 {
		version.Settings = settings
	}
	return version
}

func threadCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "thread", Short: "Write threads in a text file"}
	cmd.AddCommand(threadCreateCommand())
	return cmd
}

func threadCreateCommand() *cobra.Command {
	var plan planFlags
	cmd := &cobra.Command{
		Use: "create <file>", Short: "Make a thread from a Markdown file", Args: cobra.ExactArgs(1),
		Long: "Make a thread from a Markdown file, or from '-' for stdin. A line of --- separates one post from the next.\n\n" +
			"The file can begin with settings between two such lines: workspace, accounts, schedule and random_delay, each as `name: value`. A flag goes before a setting.",
		Example: "postmovo thread create thread.md --accounts x,bluesky --schedule next-slot",
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := readInput(cmd, args[0])
			if err != nil {
				return err
			}
			settings, texts, err := readThread(unixText(data))
			if err != nil {
				return fmt.Errorf("%s: %w", args[0], err)
			}
			for _, name := range threadSettings {
				flag := strings.ReplaceAll(name, "_", "-")
				if value := settings[name]; value != "" && !cmd.Flags().Changed(flag) {
					if err := cmd.Flags().Set(flag, value); err != nil {
						return fmt.Errorf("%s: %s cannot be %q", args[0], name, value)
					}
				}
			}
			post, err := plan.prepare(cmd)
			if err != nil {
				return err
			}
			blocks := make([]api.SegmentInput, len(texts))
			for i, text := range texts {
				blocks[i] = api.SegmentInput{ID: fmt.Sprintf("segment-%d", i+1), Body: text}
			}
			fillPlain(&post.input, joinedText(blocks), blocks, post.accounts)
			post.input.Intent, post.input.CreationPreset, post.input.ContentProfile = "thread", "thread", "thread"
			created, err := post.create()
			if err != nil {
				return err
			}
			return writerOf(post.cfg).ResultRows(created, []string{"SEGMENTS", "POST_ID", "SCHEDULED"}, [][]string{{strconv.Itoa(len(blocks)), created.ID, created.ScheduledAt}})
		},
	}
	plan.add(cmd)
	return cmd
}

var threadSettings = []string{"workspace", "accounts", "schedule", "random_delay"}

// readThread divides a file into its settings and its posts.
func readThread(text string) (map[string]string, []string, error) {
	var parts []string
	part := ""
	for line := range strings.Lines(text) {
		if strings.TrimSpace(line) == "---" {
			parts = append(parts, strings.TrimSpace(part))
			part = ""
			continue
		}
		part += line
	}
	parts = append(parts, strings.TrimSpace(part))
	var settings map[string]string
	if len(parts) > 2 && parts[0] == "" {
		var err error
		if settings, err = readSettings(parts[1]); err != nil {
			return nil, nil, err
		}
		parts = parts[1:]
		if settings != nil {
			parts = parts[1:]
		}
	}
	for i, part := range parts {
		if part == "" {
			return nil, nil, fmt.Errorf("post %d of the thread is empty", i+1)
		}
	}
	return settings, parts, nil
}

var settingLine = regexp.MustCompile(`^([A-Za-z][\w-]*):(?:\s+(.*))?$`)

// readSettings answers nil for a text that is a post and no settings.
func readSettings(text string) (map[string]string, error) {
	settings, other, known := map[string]string{}, "", false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		match := settingLine.FindStringSubmatch(line)
		if match == nil {
			other = line
			continue
		}
		name, value := match[1], match[2]
		if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		settings[name] = value
		known = known || slices.Contains(threadSettings, name)
	}
	if other != "" && known {
		return nil, fmt.Errorf("the line %q among the settings is not `name: value`", other)
	}
	if other != "" || len(settings) == 0 {
		return nil, nil
	}
	return settings, nil
}
