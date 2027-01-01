// Command postmovo works with PostMovo from the command line.
package main

import (
	"os"

	"github.com/postmovo/postmovo/apps/cli/internal/commands"
)

// version is set by the build of a release.
var version = "dev"

func main() { os.Exit(commands.Main(version)) }
