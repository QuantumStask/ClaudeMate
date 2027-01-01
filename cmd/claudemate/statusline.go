package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/statusline"
)

// runStatusline always returns 0: Claude Code hides the output of a status line
// command that fails.
func runStatusline(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("claudemate statusline", flag.ContinueOnError)
	flags.SetOutput(stderr)
	homeFlag := flags.String("home", "", "ClaudeMate directory (default: CLAUDEMATE_HOME or ~/.claudemate)")
	if _, done := parseFlags(flags, args, stderr); done {
		return 0
	}
	cfg := config.Default()
	home, err := resolveHome(*homeFlag)
	if err == nil {
		var loaded config.Config
		if loaded, err = config.Load(home); err == nil {
			cfg = loaded
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "claudemate: %v; using the default status line\n", err)
	}
	width, err := strconv.Atoi(os.Getenv("COLUMNS"))
	if err != nil {
		width = 0
	}
	line := statusline.Render(statusline.Parse(stdin), cfg.Statusline, width, time.Now())
	if os.Getenv("NO_COLOR") != "" {
		line = ansi.Strip(line)
	}
	if line != "" {
		fmt.Fprintln(stdout, line)
	}
	return 0
}
