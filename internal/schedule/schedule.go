// Package schedule registers the cleanup with the scheduler of the operating
// system: launchd, systemd or cron, and Windows Task Scheduler.
package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

// ErrUnsupported means this system has no scheduler ClaudeMate can use.
var ErrUnsupported = errors.New("no supported scheduler on this system")

// Job is the cleanup to run. The paths are absolute.
type Job struct {
	Exe       string
	ClaudeDir string
	Home      string
	When      config.Schedule
}

func (j Job) args() []string {
	return []string{"clean", "--claude-dir", j.ClaudeDir, "--home", j.Home}
}

func (j Job) validate() error {
	for _, path := range []string{j.Exe, j.ClaudeDir, j.Home} {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("%q is not an absolute path", path)
		}
		// Unit files and crontabs are line based, so a newline would add a line.
		if strings.ContainsFunc(path, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return fmt.Errorf("%q contains a control character", path)
		}
	}
	return ValidateExe(j.Exe)
}

// Status describes the registered job. Exe is the program it starts, or empty
// when that is unknown.
type Status struct {
	Installed bool
	Exe       string
}

// Scheduler manages the single ClaudeMate job of the current user.
type Scheduler interface {
	// Install creates the job or replaces the existing one.
	Install(Job) error
	// Remove deletes the job. It succeeds when there is none.
	Remove() error
	Status() (Status, error)
}

// ValidateExe refuses programs in the temporary directory, such as those built
// by "go run", because they disappear.
func ValidateExe(path string) error {
	for _, temp := range withRealPath(os.TempDir()) {
		for _, exe := range withRealPath(path) {
			rel, err := filepath.Rel(temp, exe)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return errors.New("install claudemate to a permanent location first")
			}
		}
	}
	return nil
}

func withRealPath(path string) []string {
	if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
		return []string{path, real}
	}
	return []string{path}
}
