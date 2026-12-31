package schedule

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Runner starts a program and returns its output. Tests replace it.
type Runner func(stdin, name string, args ...string) (stdout, stderr string, err error)

const commandTimeout = 30 * time.Second

func runCommand(stdin, name string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// Fixed messages, because "no crontab" is only told by its text.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// must runs a command and turns a failure into an error with its message.
func (run Runner) must(stdin, name string, args ...string) error {
	_, stderr, err := run(stdin, name, args...)
	if err != nil {
		return commandError(err, stderr, name, args...)
	}
	return nil
}

// exitCodeOf returns the code a program ended with. It is false when the program
// could not start or was killed, which says nothing about the job.
func exitCodeOf(err error) (int, bool) {
	var exit interface{ ExitCode() int }
	if !errors.As(err, &exit) || exit.ExitCode() < 0 {
		return 0, false
	}
	return exit.ExitCode(), true
}

func commandError(err error, stderr, name string, args ...string) error {
	return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr))
}
