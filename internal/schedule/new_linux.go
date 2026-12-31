package schedule

import (
	"os"
	"os/exec"
	"path/filepath"
)

// New returns the scheduler of this system: systemd when the user has a running
// instance, otherwise cron.
func New() (Scheduler, error) { return newLinux(systemdUnit, cronMarker) }

func newLinux(unit, marker string) (Scheduler, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	timer := systemd{run: runCommand, unit: unit, dir: filepath.Join(config, "systemd", "user")}
	_, cronErr := exec.LookPath("crontab")
	return chooseLinux(timer, cron{run: runCommand, marker: marker}, cronErr == nil)
}
