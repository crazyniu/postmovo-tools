package commands

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

func linkCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "link", Aliases: []string{"links"}, Short: "Make short links and count their clicks"}
	cmd.AddCommand(linkListCommand(), linkCreateCommand(), linkUpdateCommand(), linkQRCommand(), linkReportCommand())
	return cmd
}

func pathOfLinks(workspaceID string) string {
	return "/workspaces/" + url.PathEscape(workspaceID) + "/links"
}

type linkTarget struct {
	URL    string `json:"url"`
	Weight int    `json:"weight"`
}

// linkInput is what a person decides about a link. An update sends all of it:
// the server clears what is left out.
type linkInput struct {
	Destination     string       `json:"destination"`
	Domain          string       `json:"domain,omitempty"`
	Slug            string       `json:"slug,omitempty"`
	Title           string       `json:"title,omitempty"`
	Campaign        string       `json:"campaign,omitempty"`
	Tags            []string     `json:"tags,omitempty"`
	ExpiresAt       string       `json:"expires_at,omitempty"`
	NextDestination string       `json:"next_destination,omitempty"`
	SwitchAt        string       `json:"switch_at,omitempty"`
	Targets         []linkTarget `json:"targets,omitempty"`
	Origin          string       `json:"origin,omitempty"`
}

type trackedLink struct {
	linkInput
	ID       string `json:"id"`
	ShortURL string `json:"short_url"`
	Status   string `json:"status"`
	Clicks   int    `json:"clicks"`
	Revision int    `json:"revision"`
}

// linkChoice are the fields of a link on the command line.
type linkChoice struct {
	fields  linkInput
	targets []string
}

var linkFieldFlags = []string{"title", "campaign", "tag", "expires-at", "next-destination", "switch-at", "target"}

func (f *linkChoice) add(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.fields.Title, "title", "", "name of the link in PostMovo")
	flags.StringVar(&f.fields.Campaign, "campaign", "", "campaign the link belongs to")
	flags.StringSliceVar(&f.fields.Tags, "tag", nil, "tag; repeat it or separate several with commas")
	flags.StringVar(&f.fields.ExpiresAt, "expires-at", "", "RFC 3339 time at which the link stops working")
	flags.StringVar(&f.fields.NextDestination, "next-destination", "", "address the link leads to from --switch-at on")
	flags.StringVar(&f.fields.SwitchAt, "switch-at", "", "RFC 3339 time at which --next-destination takes over")
	flags.StringArrayVar(&f.targets, "target", nil, "share of the clicks for an address, as WEIGHT=URL; repeat it for each address")
}

// apply writes the flags a person gave over a link.
func (f *linkChoice) apply(cmd *cobra.Command, link *linkInput) error {
	for flag, field := range map[string]struct{ from, to *string }{
		"title": {&f.fields.Title, &link.Title}, "campaign": {&f.fields.Campaign, &link.Campaign}, "expires-at": {&f.fields.ExpiresAt, &link.ExpiresAt},
		"next-destination": {&f.fields.NextDestination, &link.NextDestination}, "switch-at": {&f.fields.SwitchAt, &link.SwitchAt},
	} {
		if cmd.Flags().Changed(flag) {
			*field.to = *field.from
		}
	}
	if cmd.Flags().Changed("tag") {
		link.Tags = commaParts(strings.Join(f.fields.Tags, ","))
	}
	if !cmd.Flags().Changed("target") {
		return nil
	}
	link.Targets = nil
	for _, text := range f.targets {
		if strings.TrimSpace(text) == "" {
			continue
		}
		// The address can have a = of its own.
		weight, address, found := strings.Cut(text, "=")
		number, err := strconv.Atoi(strings.TrimSpace(weight))
		if !found || err != nil || number < 1 || strings.TrimSpace(address) == "" {
			return fmt.Errorf("--target %q must look like 50=https://example.org", text)
		}
		link.Targets = append(link.Targets, linkTarget{URL: strings.TrimSpace(address), Weight: number})
	}
	return nil
}

func linkListCommand() *cobra.Command {
	var search string
	var limit, offset int
	cmd := &cobra.Command{
		Use: "list", Short: "List short links with their clicks", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if limit < 1 || limit > 200 {
				return errors.New("--limit must be from 1 to 200")
			}
			if offset < 0 {
				return errors.New("--offset must not be negative")
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			ctx, limit := listPages(cmd, limit)
			raw, library, err := api.Call[struct {
				Links []trackedLink `json:"links"`
			}](ctx, client, http.MethodGet, pathOfLinks(workspaceID), pageQuery(map[string]string{"q": search}, limit, offset), nil)
			if err != nil {
				return err
			}
			rows := make([][]string, len(library.Links))
			for i, link := range library.Links {
				rows[i] = []string{link.ID, link.ShortURL, link.Status, strconv.Itoa(link.Clicks), link.Destination}
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "SHORT URL", "STATUS", "CLICKS", "DESTINATION"}, rows)
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "words in the name, campaign, tags or addresses")
	cmd.Flags().IntVar(&limit, "limit", 50, "how many links to list, from 1 to 200")
	cmd.Flags().IntVar(&offset, "offset", 0, "how many links to skip")
	addAllPagesFlag(cmd)
	return cmd
}

func linkCreateCommand() *cobra.Command {
	var flags linkChoice
	var file, requestID string
	cmd := &cobra.Command{
		Use: "create [destination]", Short: "Make a short link, or up to 100 from a file", Args: cobra.MaximumNArgs(1),
		Long: "Make a short link to an address, or up to 100 links from a JSON file with an array of objects. An object takes destination, title, campaign, tags, expires_at, next_destination, switch_at, targets, domain and slug.",
		Example: "postmovo link create https://example.org/sale --campaign spring\n" +
			"postmovo link create --file links.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			links := []linkInput{{}}
			switch {
			case file != "" && (len(args) > 0 || someFlagSet(cmd, linkFieldFlags...)):
				return errors.New("--file holds everything about its links: leave out the address and the other flags")
			case file != "":
				if _, err := readJSONList(cmd, file, "link", &links); err != nil {
					return err
				}
				if len(links) > 100 {
					return fmt.Errorf("%s has %d links; make at most 100 at a time", file, len(links))
				}
			case len(args) == 0:
				return errors.New("name the address the link leads to, or pass --file")
			default:
				links[0].Destination = args[0]
				if err := flags.apply(cmd, &links[0]); err != nil {
					return err
				}
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			requestID = cmp.Or(requestID, newRequestID())
			_, created, err := api.Call[struct {
				Links []api.Item[trackedLink] `json:"links"`
			}](cmd.Context(), client, http.MethodPost, pathOfLinks(workspaceID), nil, map[string]any{"request_id": requestID, "links": links})
			if err != nil {
				return createErrorOf("link", requestID, err)
			}
			rows := make([][]string, len(created.Links))
			for i, link := range created.Links {
				rows[i] = []string{link.View.ID, link.View.ShortURL, link.View.Destination}
			}
			p := writerOf(cfg)
			err = p.ResultRows(map[string]any{"request_id": requestID, "links": created.Links}, []string{"ID", "SHORT URL", "DESTINATION"}, rows)
			p.Line("Request ID: %s", requestID)
			return err
		},
	}
	flags.add(cmd)
	cmd.Flags().StringVar(&file, "file", "", "JSON file with an array of links, or '-' for stdin")
	cmd.Flags().StringVar(&requestID, "request-id", "", "name of this request, so that repeating it makes no second link")
	return cmd
}

type linkReport struct {
	Clicks     int           `json:"clicks"`
	Partial    bool          `json:"partial"`
	Links      []trackedLink `json:"links"`
	Breakdowns []struct {
		Dimension string `json:"dimension"`
		Label     string `json:"label"`
		Clicks    int    `json:"clicks"`
	} `json:"breakdowns"`
}

func linkUpdateCommand() *cobra.Command {
	var flags linkChoice
	var destination, status string
	cmd := &cobra.Command{
		Use: "update <link-id>", Short: "Change a link; what you do not name stays", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !someFlagSet(cmd, append([]string{"destination", "status"}, linkFieldFlags...)...) {
				return errors.New("pass a flag to change; an empty value clears it")
			}
			if err := oneOf("--status", status, "active", "paused", "archived"); err != nil {
				return err
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			// The report is the one place that gives a single link by its ID.
			_, report, err := api.Call[linkReport](cmd.Context(), client, http.MethodGet, pathOfLinks(workspaceID)+"/report", url.Values{"link_id": {args[0]}, "days": {"7"}}, nil)
			if err != nil {
				return err
			}
			var link *trackedLink
			for i := range report.Links {
				if report.Links[i].ID == args[0] {
					link = &report.Links[i]
				}
			}
			if link == nil {
				return fmt.Errorf("link %s not found", args[0])
			}
			if err := flags.apply(cmd, &link.linkInput); err != nil {
				return err
			}
			raw, updated, err := api.Call[trackedLink](cmd.Context(), client, http.MethodPatch, pathOfLinks(workspaceID)+"/"+url.PathEscape(args[0]), nil, struct {
				linkInput
				Status   string `json:"status"`
				Revision int    `json:"revision"`
			}{withDestination(link.linkInput, destination), cmp.Or(status, link.Status), link.Revision})
			if err != nil {
				return err
			}
			return writerOf(cfg).ResultRows(raw, []string{"ID", "SHORT URL", "STATUS", "DESTINATION"}, [][]string{{updated.ID, updated.ShortURL, updated.Status, updated.Destination}})
		},
	}
	flags.add(cmd)
	cmd.Flags().StringVar(&destination, "destination", "", "address the link leads to")
	cmd.Flags().StringVar(&status, "status", "", "active, paused or archived")
	return cmd
}

func withDestination(link linkInput, destination string) linkInput {
	link.Destination = cmp.Or(destination, link.Destination)
	return link
}

func linkQRCommand() *cobra.Command {
	var format, path string
	cmd := &cobra.Command{
		Use: "qr <link-id>", Short: "Save the QR code of a link as a picture", Args: cobra.ExactArgs(1),
		Example: "postmovo link qr link-1 -o sale.png\npostmovo link qr link-1 --format svg -o sale.svg",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := oneOf("--format", format, "png", "svg"); err != nil {
				return err
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			if path == "" && !cfg.AsJSON {
				return errors.New("--output is required, or pass --json for a data URL")
			}
			_, code, err := api.Call[struct {
				DataURL string `json:"data_url"`
			}](cmd.Context(), client, http.MethodGet, pathOfLinks(workspaceID)+"/"+url.PathEscape(args[0])+"/qr", url.Values{"format": {format}}, nil)
			if err != nil {
				return err
			}
			if path == "" {
				return writerOf(cfg).JSON(map[string]string{"link_id": args[0], "format": format, "data_url": code.DataURL})
			}
			_, encoded, found := strings.Cut(code.DataURL, ";base64,")
			picture, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || !found {
				return errors.New("the server sent no picture")
			}
			if err := os.WriteFile(path, picture, 0o644); err != nil { // a picture to share
				return err
			}
			return writerOf(cfg).Done(map[string]string{"link_id": args[0], "format": format, "path": path}, "Saved %s.", path)
		},
	}
	cmd.Flags().StringVar(&format, "format", "png", "png or svg")
	cmd.Flags().StringVarP(&path, "output", "o", "", "file to write")
	return cmd
}

func linkReportCommand() *cobra.Command {
	var linkID, postID string
	var days int
	cmd := &cobra.Command{
		Use: "report", Short: "Count the clicks on links by day, country, network and more", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := oneOf("--days", strconv.Itoa(days), "7", "30", "90", "365"); err != nil {
				return err
			}
			cfg, client, workspaceID, err := signedInWorkspace(cmd)
			if err != nil {
				return err
			}
			query := pageQuery(map[string]string{"link_id": linkID, "publication_id": postID, "days": strconv.Itoa(days)}, 0, 0)
			raw, report, err := api.Call[linkReport](cmd.Context(), client, http.MethodGet, pathOfLinks(workspaceID)+"/report", query, nil)
			if err != nil {
				return err
			}
			rows := [][]string{{"total", "", strconv.Itoa(report.Clicks)}}
			for _, row := range report.Breakdowns {
				rows = append(rows, []string{row.Dimension, row.Label, strconv.Itoa(row.Clicks)})
			}
			p := writerOf(cfg)
			err = p.ResultRows(raw, []string{"GROUP", "VALUE", "CLICKS"}, rows)
			if report.Partial {
				p.Line("Some clicks are missing from this report.")
			}
			return err
		},
	}
	cmd.Flags().StringVar(&linkID, "link-id", "", "only one link")
	cmd.Flags().StringVar(&postID, "post-id", "", "only the links of one post")
	cmd.Flags().IntVar(&days, "days", 30, "days to look back: 7, 30, 90 or 365")
	cmd.MarkFlagsMutuallyExclusive("link-id", "post-id")
	return cmd
}
