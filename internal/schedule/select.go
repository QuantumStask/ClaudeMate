package schedule

import "errors"

var errStranded = errors.New("a systemd timer is installed, but systemd does not answer; " +
	"run claudemate from your normal login session")

// chooseLinux prefers systemd and falls back to cron. A timer that exists while
// systemd is out of reach, for example under "su", can be neither removed nor
// replaced, and adding a cron job would run the cleanup twice.
func chooseLinux(timer systemd, table cron, hasCron bool) (Scheduler, error) {
	_, _, err := timer.run("", "systemctl", "--user", "show-environment")
	switch {
	case err == nil && hasCron:
		return linuxScheduler{timer: timer, table: table}, nil
	case err == nil:
		return timer, nil
	case timer.installed():
		return stranded{}, nil
	case hasCron:
		return table, nil
	}
	return nil, ErrUnsupported
}

type stranded struct{}

func (stranded) Install(Job) error       { return errStranded }
func (stranded) Remove() error           { return errStranded }
func (stranded) Status() (Status, error) { return Status{}, errStranded }

// linuxScheduler uses systemd and clears a cron job left from a time when
// systemd was not available, so the cleanup never runs twice.
type linuxScheduler struct {
	timer systemd
	table cron
}

func (s linuxScheduler) removeCron() error {
	err := s.table.Remove()
	if errors.Is(err, errCronDenied) {
		return nil // a user who may not use cron has no cron job
	}
	return err
}

func (s linuxScheduler) Install(j Job) error {
	// Cron goes first: on an error nothing new has been registered yet.
	if err := s.removeCron(); err != nil {
		return err
	}
	return s.timer.Install(j)
}

func (s linuxScheduler) Remove() error {
	return errors.Join(s.timer.Remove(), s.removeCron())
}

func (s linuxScheduler) Status() (Status, error) {
	if status, err := s.timer.Status(); err != nil || status.Installed {
		return status, err
	}
	status, err := s.table.Status()
	if errors.Is(err, errCronDenied) {
		return Status{}, nil
	}
	return status, err
}
