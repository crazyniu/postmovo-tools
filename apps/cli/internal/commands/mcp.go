package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/pflag"

	"github.com/postmovo/postmovo/apps/cli/internal/bridge"
	"github.com/postmovo/postmovo/apps/cli/internal/config"
)

// MainMCP runs postmovo-mcp and returns the process exit code.
func MainMCP(version string) int {
	return runMCP(context.Background(), version, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}

func runMCP(ctx context.Context, version string, args []string, in io.Reader, out, messages io.Writer) int {
	flags := pflag.NewFlagSet("postmovo-mcp", pflag.ContinueOnError)
	flags.SetOutput(messages)
	flags.String("profile", "", "profile to use")
	flags.String("instance", "", "address of PostMovo")
	flags.String("token", "", "API key; POSTMOVO_TOKEN keeps it out of the list of running programs")
	showVersion := flags.Bool("version", false, "print the version")
	showEndpoint := flags.Bool("print-endpoint", false, "print the address the messages go to")
	flags.Usage = func() {
		_, _ = fmt.Fprintf(messages, "Connects a program that speaks MCP over standard input and output with PostMovo.\nSign in with `postmovo auth login` first.\n\nUsage:\n  postmovo-mcp [flags]\n\nFlags:\n%s", flags.FlagUsages())
	}
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		if errors.Is(err, pflag.ErrHelp) {
			return 0
		}
		if err == nil {
			err = fmt.Errorf("unknown argument %q", flags.Arg(0))
		}
		_, _ = fmt.Fprintln(messages, "error:", err)
		return 2
	}
	if *showVersion {
		_, _ = fmt.Fprintln(out, "postmovo-mcp", version)
		return 0
	}
	if err := carryMCP(ctx, version, flags, *showEndpoint, in, out); err != nil {
		_, _ = fmt.Fprintln(messages, "error:", err)
		return 1
	}
	return 0
}

func carryMCP(ctx context.Context, version string, flags *pflag.FlagSet, showEndpoint bool, in io.Reader, out io.Writer) error {
	cfg, err := config.Load(flags)
	if err != nil {
		return err
	}
	if err := cfg.CheckProfile(); err != nil {
		return err
	}
	endpoint, err := bridge.Endpoint(cfg.Instance)
	if err != nil {
		return err
	}
	if showEndpoint {
		_, err := fmt.Fprintln(out, endpoint)
		return err
	}
	token, _, err := tokenOf(cfg)
	if err != nil {
		return err
	}
	return bridge.New(endpoint, token, "postmovo-mcp/"+version).Run(ctx, in, out)
}
