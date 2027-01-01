// Command postmovo-mcp lets programs that speak MCP over standard input and
// output work with PostMovo.
package main

import (
	"os"

	"github.com/postmovo/postmovo/apps/cli/internal/commands"
)

// version is set by the build of a release.
var version = "dev"

func main() { os.Exit(commands.MainMCP(version)) }
