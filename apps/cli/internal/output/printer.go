// Package output prints results as JSON or as a table.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Writer writes the result of a command. As JSON it prints nothing but the
// JSON; quiet it prints nothing but that.
type Writer struct {
	Out    io.Writer
	AsJSON bool
	Quiet  bool
}

// JSON prints a value with two spaces of indent.
func (p *Writer) JSON(value any) error {
	encoder := json.NewEncoder(p.Out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

// Line prints one line for people.
func (p *Writer) Line(format string, args ...any) {
	if p.AsJSON || p.Quiet {
		return
	}
	_, _ = fmt.Fprintf(p.Out, format+"\n", args...)
}

// Done prints a value as JSON or a sentence about it.
func (p *Writer) Done(value any, format string, args ...any) error {
	if p.AsJSON {
		return p.JSON(value)
	}
	p.Line(format, args...)
	return nil
}

// ResultRows prints a value as JSON or a table of it.
func (p *Writer) ResultRows(value any, header []string, rows [][]string) error {
	if p.AsJSON {
		return p.JSON(value)
	}
	p.Rows(header, rows)
	return nil
}

// Rows prints columns two spaces apart.
func (p *Writer) Rows(header []string, rows [][]string) {
	if p.AsJSON || p.Quiet {
		return
	}
	lines := make([][]string, 0, len(rows)+1)
	lines = append(lines, header)
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, value := range row {
			if cells[i] = Line(value); cells[i] == "" {
				cells[i] = "-"
			}
		}
		lines = append(lines, cells)
	}
	widths := make([]int, len(header))
	for _, line := range lines {
		for i, cell := range line {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	var text strings.Builder
	for _, line := range lines {
		for i, cell := range line {
			text.WriteString(cell)
			if i < len(line)-1 {
				text.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
			}
		}
		text.WriteByte('\n')
	}
	_, _ = io.WriteString(p.Out, text.String())
}

// Line makes one line of a text. Control characters go too: they come from
// strangers' comments and could steer the terminal.
func Line(text string) string {
	if !strings.ContainsFunc(text, unicode.IsControl) {
		return text
	}
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }), " ")
}
