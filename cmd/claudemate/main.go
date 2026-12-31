// Command claudemate cleans up Claude Code data on a schedule and builds a
// status line for Claude Code.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: claudemate [command]

Commands:
  clean        Move old Claude Code sessions to the trash
  statusline   Print the status line (called by Claude Code)

Options:
  -h, --help   Show this help
  --version    Show the version

Run claudemate without a command in a terminal to open the interface.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		if !isTerminal(stdout) {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if err := openInterface(); err != nil {
			fmt.Fprintf(stderr, "claudemate: %v\n", err)
			return 1
		}
		return 0
	}
	switch args[0] {
	case "clean":
		return runClean(args[1:], stdout, stderr)
	case "statusline":
		return runStatusline(args[1:], stdin, stdout, stderr)
	case "--version", "version":
		fmt.Fprintf(stdout, "claudemate %s\n", version)
		return 0
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "claudemate: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
