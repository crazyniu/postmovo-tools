// Command postmovo-docs writes the page of the documentation that lists every
// command of postmovo.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/postmovo/postmovo/apps/cli/internal/commands"
)

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: postmovo-docs <file>")
		os.Exit(2)
	}
	err := os.MkdirAll(filepath.Dir(os.Args[1]), 0o755)
	if err == nil {
		err = os.WriteFile(os.Args[1], []byte(commands.Reference()), 0o644)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
