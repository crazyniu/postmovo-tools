package commands

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
	"github.com/postmovo/postmovo/apps/cli/internal/output"
	"github.com/postmovo/postmovo/apps/cli/internal/schedule"
)

func readInput(cmd *cobra.Command, path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(cmd.InOrStdin())
	}
	return os.ReadFile(path)
}

// textOfFlags is the text of --content or of the file. The line end that
// every editor puts after the last line is no part of it.
func textOfFlags(cmd *cobra.Command, content, file string) (string, error) {
	data := []byte(content)
	if file != "" {
		var err error
		if data, err = readInput(cmd, file); err != nil {
			return "", err
		}
	}
	return strings.TrimSuffix(unixText(data), "\n"), nil
}

func unixText(data []byte) string {
	return strings.ReplaceAll(string(plainText(data)), "\r\n", "\n")
}

// readJSONList reads what a person wrote for the API and returns it unchanged
// as well. A field the API does not know is a mistake, which would else be lost
// in silence.
func readJSONList[T any](cmd *cobra.Command, file, noun string, list *[]T) (json.RawMessage, error) {
	data, err := readInput(cmd, file)
	if err != nil {
		return nil, err
	}
	data = plainText(data)
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(list); err != nil {
		return nil, fmt.Errorf("%s must hold a JSON array of %ss: %w", file, noun, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s has something after the array of %ss", file, noun)
	}
	if len(*list) == 0 {
		return nil, fmt.Errorf("%s must hold at least one %s", file, noun)
	}
	return data, nil
}

// openingLine is the first line with something in it.
func openingLine(text string) string {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func newRequestID() string { return "cli-" + strings.ToLower(rand.Text()) }

// timeOfFlag reads a time on the clock of a zone. No time means a draft.
func timeOfFlag(text, timezone string) (*time.Time, schedule.Source, error) {
	return schedule.Parse(text, schedule.Options{Now: time.Now(), Zone: schedule.MustZone(timezone)})
}

// askAboutTime shows how a time in words was understood. A script
// has nobody to ask, so it goes on.
func askAboutTime(cfg *config.Settings, at *time.Time, source schedule.Source) error {
	if at == nil || source != schedule.Natural || cfg.Yes || cfg.AsJSON {
		return nil
	}
	moment := at.Format("Monday, 2 January 2006 15:04 MST")
	if !output.IsTerminal(cfg.Stdin) {
		if !cfg.Quiet {
			_, _ = fmt.Fprintln(cfg.Stderr, "Time:", moment)
		}
		return nil
	}
	return ask(cfg, "Schedule for "+moment+"? [Y/n] ", true)
}

// mediaFile is one --media: a file on this computer or a file of the library.
type mediaFile struct {
	value, alt string
	localFile  bool
}

// mediaOfFlags reads what --media and --media-alt name. A value can list
// several files with commas, unless a file has the comma in its name.
func mediaOfFlags(values, altTexts []string) []mediaFile {
	var inputs []mediaFile
	for i, value := range values {
		parts, altText := []string{value}, ""
		if !exists(value) {
			parts = commaParts(value)
		}
		if len(parts) == 1 && i < len(altTexts) {
			altText = altTexts[i]
		}
		for _, part := range parts {
			inputs = append(inputs, mediaFile{value: part, alt: altText, localFile: exists(part)})
		}
	}
	return inputs
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// looksLikePath tells a file that is not there from an unknown ID.
func looksLikePath(value string) bool { return strings.ContainsAny(value, `/\.`) }

func mediaIDCandidates(inputs []mediaFile) []string {
	var ids []string
	for _, input := range inputs {
		if !input.localFile && !looksLikePath(input.value) && !slices.Contains(ids, input.value) {
			ids = append(ids, input.value)
		}
	}
	return ids
}

// checkMedia finds everything that is wrong with the files before the first of
// them is sent.
func checkMedia(inputs []mediaFile, known map[string]bool) error {
	for _, input := range inputs {
		switch {
		case input.localFile:
			if _, err := api.CheckFile(input.value); err != nil {
				return err
			}
		case known[input.value]:
		case looksLikePath(input.value):
			return fmt.Errorf("file %s not found", input.value)
		default:
			return fmt.Errorf("media %q is not an existing file or known media id", input.value)
		}
	}
	return nil
}

// uploadMedia sends the files of this computer and names all of them by ID.
func uploadMedia(cmd *cobra.Command, client *api.Client, workspaceID string, inputs []mediaFile) ([]api.MediaInput, error) {
	media := make([]api.MediaInput, len(inputs))
	for i, input := range inputs {
		media[i].MediaID = input.value
		if input.localFile {
			sent, err := client.UploadFile(cmd.Context(), workspaceID, input.value, input.alt)
			if err != nil {
				return nil, fmt.Errorf("upload %s: %w", input.value, err)
			}
			media[i].MediaID = sent.View.ID
		} else if input.alt != "" {
			media[i].AltText = &input.alt
		}
	}
	return media, nil
}

// mediaFlags are the files of a post on the command line.
type mediaFlags struct{ files, altTexts []string }

func (f *mediaFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringArrayVar(&f.files, "media", nil, "file or media ID; repeat it for more, or separate several with commas")
	cmd.Flags().StringArrayVar(&f.altTexts, "media-alt", nil, "description of the --media in the same place; repeat it in the same order")
}

func (f *mediaFlags) prepare(cmd *cobra.Command, client *api.Client, workspaceID string) ([]api.MediaInput, error) {
	if len(f.altTexts) > len(f.files) {
		return nil, errors.New("there are more --media-alt than --media")
	}
	inputs := mediaOfFlags(f.files, f.altTexts)
	known, err := client.FindMediaIDs(cmd.Context(), workspaceID, mediaIDCandidates(inputs))
	if err != nil {
		return nil, err
	}
	if err := checkMedia(inputs, known); err != nil {
		return nil, err
	}
	return uploadMedia(cmd, client, workspaceID, inputs)
}

// textFlags are the text of a post, as one text or in blocks.
type textFlags struct{ content, file, segmentsFile string }

func (f *textFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.content, "content", "", "text of the post")
	cmd.Flags().StringVar(&f.file, "file", "", "read the text from a file or '-' for stdin")
	cmd.Flags().StringVar(&f.segmentsFile, "segments-file", "", "read the blocks of a thread from a JSON array in a file or '-' for stdin")
	cmd.MarkFlagsMutuallyExclusive("content", "file", "segments-file")
}

// read returns the whole text, and its blocks when it came in blocks.
func (f *textFlags) read(cmd *cobra.Command) (string, []api.SegmentInput, error) {
	if f.segmentsFile == "" {
		text, err := textOfFlags(cmd, f.content, f.file)
		return text, nil, err
	}
	var blocks []api.SegmentInput
	if _, err := readJSONList(cmd, f.segmentsFile, "block", &blocks); err != nil {
		return "", nil, err
	}
	return joinedText(blocks), blocks, nil
}

func joinedText(blocks []api.SegmentInput) string {
	var texts []string
	for _, block := range blocks {
		if text := strings.TrimSpace(block.Body); text != "" {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n\n")
}

// addToFirstBlock puts files into blocks from a file. Files at the top of a
// post would be lost beside its blocks.
func addToFirstBlock(blocks []api.SegmentInput, media []api.MediaInput) error {
	if len(media) == 0 {
		return nil
	}
	if len(blocks[0].Media) > 0 {
		return errors.New("the first block has media of its own: name the files there or with --media, not both")
	}
	blocks[0].Media = media
	return nil
}
