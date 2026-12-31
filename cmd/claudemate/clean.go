package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/text"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

func runClean(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("claudemate clean", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dryRun := flags.Bool("dry-run", false, "list what would be moved or deleted without changing anything")
	// A scheduled job does not get the user's shell environment, so it passes
	// both directories explicitly.
	claudeDir := flags.String("claude-dir", "", "Claude Code directory (default: CLAUDE_CONFIG_DIR or ~/.claude)")
	homeDir := flags.String("home", "", "ClaudeMate directory (default: CLAUDEMATE_HOME or ~/.claudemate)")
	if code, done := parseFlags(flags, args, stderr); done {
		return code
	}
	if err := clean(*homeDir, *claudeDir, *dryRun, stdout); err != nil {
		fmt.Fprintf(stderr, "claudemate: %v\n", err)
		return 1
	}
	return 0
}

// parseFlags reports done when the command should stop with the given code.
func parseFlags(flags *flag.FlagSet, args []string, stderr io.Writer) (code int, done bool) {
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0, true
	case err != nil:
		return 2, true
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n", flags.Name(), flags.Arg(0))
		return 2, true
	}
	return 0, false
}

func resolveHome(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	return config.Home()
}

func clean(homeFlag, claudeFlag string, dryRun bool, stdout io.Writer) error {
	home, err := resolveHome(homeFlag)
	if err != nil {
		return err
	}
	cfg, err := config.Load(home)
	if err != nil {
		return err
	}
	dir, err := claudedir.Resolve(claudeFlag)
	if err != nil {
		return err
	}
	if dryRun {
		plan, err := cleanup.Plan(dir, cfg.Cleanup, time.Now())
		if err != nil {
			return err
		}
		expired := trash.Open(home).Expired(cfg.Cleanup.TrashAge(), time.Now())
		fmt.Fprintf(stdout, "Would move %s. Would delete %s from the trash.\n",
			printCandidates(stdout, plan), text.Count(len(expired), "expired item"))
		return nil
	}
	result, err := cleanup.Run(dir, home, cfg.Cleanup, time.Now())
	if err != nil && len(result.Moved)+len(result.Skipped)+result.Purged == 0 {
		return err // a summary of zeros would look like a finished cleanup
	}
	total := printCandidates(stdout, result.Moved)
	for _, line := range result.Skipped {
		fmt.Fprintf(stdout, "Skipped %s\n", line)
	}
	fmt.Fprintf(stdout, "Moved %s. Deleted %s from the trash.\n", total, text.Count(result.Purged, "expired item"))
	return err
}

// printCandidates writes one line per candidate and returns the total.
func printCandidates(w io.Writer, candidates []cleanup.Candidate) string {
	var bytes int64
	for _, c := range candidates {
		bytes += c.Size
		name := c.SessionID
		if name == "" {
			name = text.Count(len(c.Paths), "file")
		}
		fmt.Fprintf(w, "%-36s  %7s  %-26s  %s\n", name, text.Size(c.Size), c.Reason, text.Clean(c.CWD))
	}
	return text.Count(len(candidates), "item") + ", " + text.Size(bytes)
}
