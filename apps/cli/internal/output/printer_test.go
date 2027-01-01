package output

import (
	"strings"
	"testing"
)

func TestAValueStaysInItsPlaceInTheTable(t *testing.T) {
	var out strings.Builder
	printer := Writer{Out: &out}
	printer.Rows([]string{"ID", "TEXT", "STATUS"}, [][]string{
		{"1", "One\tline\r\nand another\x1b[2J", "draft"},
		{"22", "", "sent"},
		{"3", "Grüße", ""},
	})
	want := `ID  TEXT                      STATUS
1   One line and another [2J  draft
22  -                         sent
3   Grüße                     -
`
	if out.String() != want {
		t.Errorf("table:\n%s", out.String())
	}
}

func TestQuietPrintsOnlyJSON(t *testing.T) {
	var out strings.Builder
	printer := Writer{Out: &out, Quiet: true}
	printer.Rows([]string{"ID"}, [][]string{{"1"}})
	if err := printer.Done(1, "Done."); err != nil || out.String() != "" {
		t.Errorf("quiet printed %q, %v", out.String(), err)
	}
	printer.AsJSON = true
	if err := printer.ResultRows([]string{"a&b"}, nil, nil); err != nil || out.String() != "[\n  \"a&b\"\n]\n" {
		t.Errorf("JSON = %q, %v", out.String(), err)
	}
}
