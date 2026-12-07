package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

const usage = `git-intent: temporary Git panels over MCP
  git-intent mcp [--no-open] [-C legacy-repo-scope]
The AI supplies the target repository as worktree on each panel-opening call.
Implemented: conflict editor, commit graph, file/line history and local uncommitted changes panels.
Windows first, macOS second. Requires Go >=1.25 to build and Git to run.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) == 1 || (len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h")) {
		fmt.Print(usage)
		return
	}
	if os.Args[1] != "mcp" {
		fmt.Fprintln(os.Stderr, "unknown command:", os.Args[1])
		os.Exit(1)
	}
	if err := runMCP(ctx, os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
