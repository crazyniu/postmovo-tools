package commands

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The help takes a word between backquotes for the name of the flag's value.
func TestTheHelpNamesNoFlagByAccident(t *testing.T) {
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			if strings.Contains(flag.Usage, "`") {
				t.Errorf("%s --%s: %s", cmd.CommandPath(), flag.Name, flag.Usage)
			}
		})
		for _, below := range cmd.Commands() {
			walk(below)
		}
	}
	walk(Root("test"))
}

func TestTheReferenceIsTheSameTwiceAndSafeInMDX(t *testing.T) {
	page := Reference()
	if page != Reference() {
		t.Error("two runs give two pages")
	}
	// Outside of code MDX reads < and { as the start of a component.
	text := regexp.MustCompile("(?s)```.*?```|`[^`\n]*`|\\{/\\*.*?\\*/\\}").ReplaceAllString(page, "")
	for line := range strings.Lines(text) {
		if strings.ContainsAny(line, "<{") {
			t.Errorf("unsafe line: %s", line)
		}
	}
	for _, want := range []string{"## postmovo post\n", "### postmovo post create\n", "`--content-profile`", "`DIRECT_POST`"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}
