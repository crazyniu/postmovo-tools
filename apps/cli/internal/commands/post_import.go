package commands

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/accountpicker"
	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

const (
	maxImportRows = 200
	// The server takes no more.
	maxTagsPerPost = 50
	importToQueue  = "queue"
)

var importColumns = []string{"text", "title", "accounts", "schedule", "media", "alt_text", "tags"}

type importRow struct {
	Row         int        `json:"row"`
	Text        string     `json:"text"`
	Title       string     `json:"title"`
	AccountIDs  []string   `json:"account_ids"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
	Queue       bool       `json:"queue,omitempty"`
	Media       []string   `json:"media,omitempty"`
	AltText     []string   `json:"alt_text,omitempty"`
	TagIDs      []string   `json:"tag_ids,omitempty"`
	Status      string     `json:"status"`
	PostID      string     `json:"post_id,omitempty"`
	Error       string     `json:"error,omitempty"`
	key         string
}

func (row *importRow) when() string {
	switch {
	case row.Queue:
		return importToQueue
	case row.ScheduledAt != nil:
		return row.ScheduledAt.Format(time.RFC3339)
	default:
		return "draft"
	}
}

func postImportCommand() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use: "import <file.csv>", Short: "Create posts from a CSV file", Args: cobra.ExactArgs(1),
		Long: "Create up to 200 posts from a CSV file, or from - for stdin, together with --yes or --dry-run. The first line names the columns: text, title, accounts, schedule, media, alt_text and tags. Only text or media is needed.\n\n" +
			"Separate several accounts, files, alt texts or tags in one cell with a semicolon. schedule takes a time as in post create, queue for each channel's next free time, or nothing for a draft.\n\n" +
			"Every row is checked first; with a problem in any row nothing is created. Running the same file again within 24 hours does not create a post twice.",
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := readInput(cmd, args[0])
			if err != nil {
				return err
			}
			records, err := parseImport(data)
			if err != nil {
				return err
			}
			cfg, client, workspaceID, settings, err := signedInFor(cmd)
			if err != nil {
				return err
			}
			// The posts use up stdin, so nobody can answer the question there.
			if args[0] == "-" && !dryRun && !cfg.Yes {
				return errors.New("posts from stdin need a yes: add --yes to create them, or --dry-run to check them first")
			}
			rows, err := planImport(cmd, client, workspaceID, settings.Timezone, records)
			if err != nil {
				return err
			}
			finish := func(verb string) error {
				if err := showList(cfg, rows, []string{"ROW", "STATUS", "SCHEDULED", "ACCOUNTS", "POST", "TEXT"}, "", importTableRow); err != nil {
					return err
				}
				failed := 0
				for _, row := range rows {
					if row.Error != "" {
						failed++
					}
				}
				if failed > 0 {
					return fmt.Errorf("%d of %d rows %s", failed, len(rows), verb)
				}
				return nil
			}
			if slices.ContainsFunc(rows, func(row *importRow) bool { return row.Error != "" }) {
				return finish("have a problem; nothing was created")
			}
			if dryRun {
				return finish("")
			}
			if !cfg.Yes {
				if !cfg.AsJSON {
					if err := finish(""); err != nil {
						return err
					}
				}
				if err := askYes(cfg, fmt.Sprintf("Create %d post(s)?", len(rows))); err != nil {
					return err
				}
			}
			for i, row := range rows {
				err := importPost(cmd, client, workspaceID, row)
				if err == nil {
					continue
				}
				row.Status, row.Error = "failed", err.Error()
				var answer *api.Error
				if errors.As(err, &answer) && answer.StatusCode == http.StatusTooManyRequests {
					for _, rest := range rows[i+1:] {
						rest.Status, rest.Error = "not started", "the request limit was reached"
					}
					break
				}
			}
			return finish("failed; run the same file again to finish them, the others are not created twice")
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "check every row and show the plan without creating anything")
	return cmd
}

func importTableRow(row *importRow) []string {
	note := shortText(row.Text, 50)
	if row.Error != "" {
		note = row.Error
	}
	return []string{fmt.Sprint(row.Row), row.Status, row.when(), fmt.Sprint(len(row.AccountIDs)), orDash(row.PostID), note}
}

func parseImport(data []byte) ([]map[string]string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	lines, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read CSV: %w", err)
	}
	if len(lines) < 2 {
		return nil, fmt.Errorf("the CSV needs a line with column names and at least one row")
	}
	if len(lines)-1 > maxImportRows {
		return nil, fmt.Errorf("the CSV has %d rows; import at most %d at a time", len(lines)-1, maxImportRows)
	}
	header := lines[0]
	for i := range header {
		header[i] = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(header[i])), " ", "_")
		if !slices.Contains(importColumns, header[i]) {
			return nil, fmt.Errorf("unknown column %q; use %s", header[i], strings.Join(importColumns, ", "))
		}
		if slices.Contains(header[:i], header[i]) {
			return nil, fmt.Errorf("column %q appears twice", header[i])
		}
	}
	records := make([]map[string]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		record := make(map[string]string, len(header))
		for i, name := range header {
			record[name] = strings.TrimSpace(line[i])
		}
		records = append(records, record)
	}
	return records, nil
}

func splitCell(cell string) []string {
	parts := strings.Split(cell, ";")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return slices.DeleteFunc(parts, func(part string) bool { return part == "" })
}

// Alt text follows media by position, so an empty slot means that
// the corresponding file has no supplied description.
func splitAltTextCell(cell string) []string {
	if cell == "" {
		return nil
	}
	parts := strings.Split(cell, ";")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func planImport(cmd *cobra.Command, client *api.Client, workspaceID, timezone string, records []map[string]string) ([]*importRow, error) {
	accounts, err := client.Channels(cmd.Context(), workspaceID)
	if err != nil {
		return nil, err
	}
	var tags []contentTag
	if slices.ContainsFunc(records, func(record map[string]string) bool { return record["tags"] != "" }) {
		if tags, err = listTags(cmd, client, workspaceID); err != nil {
			return nil, err
		}
	}
	var ids []string
	for _, record := range records {
		ids = append(ids, mediaIDCandidates(mediaOfFlags(splitCell(record["media"]), nil))...)
	}
	existingMedia, err := client.FindMediaIDs(cmd.Context(), workspaceID, ids)
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	rows := make([]*importRow, len(records))
	for i, record := range records {
		row := &importRow{Row: i + 2, Text: record["text"], Title: record["title"], Media: splitCell(record["media"]), AltText: splitAltTextCell(record["alt_text"]), Status: "ready"}
		if err := row.resolve(timezone, record, accounts, tags, existingMedia); err != nil {
			row.Status, row.Error = "problem", err.Error()
		}
		// The key follows the row's words, not its place, so rows can be added
		// or removed between two runs. Equal rows count up.
		content := make([]string, 0, len(importColumns)+1)
		for _, name := range importColumns {
			content = append(content, record[name])
		}
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(append(content, workspaceID), "\x00"))))[:40]
		seen[digest]++
		row.key = fmt.Sprintf("import-%s-%d", digest, seen[digest])
		rows[i] = row
	}
	return rows, nil
}

func (row *importRow) resolve(timezone string, record map[string]string, accounts []api.SocialAccount, tags []contentTag, existingMedia map[string]bool) error {
	if row.Text == "" && len(row.Media) == 0 {
		return fmt.Errorf("text or media is required")
	}
	chosen, err := accountpicker.Resolve(splitCell(strings.ReplaceAll(record["accounts"], ",", ";")), accounts)
	if err != nil {
		return err
	}
	row.AccountIDs = accountpicker.IDs(chosen)
	if row.TagIDs, err = matchTags(tags, splitCell(record["tags"])); err != nil {
		return err
	}
	if len(row.TagIDs) > maxTagsPerPost {
		return fmt.Errorf("a post takes at most %d tags", maxTagsPerPost)
	}
	if err := checkMedia(mediaOfFlags(row.Media, row.AltText), existingMedia); err != nil {
		return err
	}
	schedule := record["schedule"]
	switch {
	case isQueueSchedule(schedule):
		row.Queue = true
	default:
		if row.ScheduledAt, _, err = timeOfFlag(schedule, timezone); err != nil {
			return err
		}
	}
	if len(row.AccountIDs) == 0 && (row.Queue || row.ScheduledAt != nil) {
		return fmt.Errorf("a scheduled post needs an account")
	}
	return nil
}

func importPost(cmd *cobra.Command, client *api.Client, workspaceID string, row *importRow) error {
	media, err := uploadMedia(cmd, client, workspaceID, mediaOfFlags(row.Media, row.AltText))
	if err != nil {
		return err
	}
	ctx := api.WithRequestKey(cmd.Context(), row.key)
	post, err := client.AddPublication(ctx, api.NewPublication{
		WorkspaceID: workspaceID, SourceText: row.Text, Title: cmp.Or(row.Title, openingLine(row.Text), untitledPost),
		Intent: "post", CreationPreset: "post", ContentProfile: "short_text",
		SocialAccountIDs: row.AccountIDs, ScheduledAt: row.ScheduledAt, Media: media,
	})
	if err != nil {
		return err
	}
	row.PostID, row.Status = post.ID, "draft"
	if len(row.TagIDs) > 0 {
		if err := setPostTags(cmd, client, workspaceID, post.ID, row.TagIDs); err != nil {
			return fmt.Errorf("draft saved, but not tagged: %w", err)
		}
	}
	switch {
	case row.ScheduledAt != nil:
		if _, err := client.PlanPublication(ctx, post.ID, post.Revision); err != nil {
			return fmt.Errorf("draft saved, but not scheduled: %w", err)
		}
		row.Status = "scheduled"
	case row.Queue:
		if err := queueNewPost(cmd, client, post); err != nil {
			return fmt.Errorf("draft saved, but not queued: %w", err)
		}
		row.Status = "queued"
	}
	return nil
}
