package schedule

import (
	"os"
	"path/filepath"
)

// New returns the scheduler of this system.
func New() (Scheduler, error) {
	l, err := newLaunchd(launchdLabel)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func newLaunchd(label string) (launchd, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return launchd{}, err
	}
	return launchd{
		run:    runCommand,
		label:  label,
		agents: filepath.Join(home, "Library", "LaunchAgents"),
		uid:    os.Getuid(),
	}, nil
}
