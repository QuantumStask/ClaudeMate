package schedule

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

const systemdUnit = "claudemate-cleanup"

type systemd struct {
	run  Runner
	unit string
	dir  string // the user unit directory
}

func (s systemd) path(suffix string) string { return filepath.Join(s.dir, s.unit+suffix) }

func (s systemd) Install(j Job) error {
	if err := j.validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	service, timer := systemdUnits(j)
	if err := fsutil.WriteAtomic(s.path(".service"), []byte(service), 0o644); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(s.path(".timer"), []byte(timer), 0o644); err != nil {
		return err
	}
	err := s.run.must("", "systemctl", "--user", "daemon-reload")
	if err == nil {
		err = s.run.must("", "systemctl", "--user", "enable", s.unit+".timer")
	}
	if err == nil {
		// restart also applies a new time to a timer that already runs.
		err = s.run.must("", "systemctl", "--user", "restart", s.unit+".timer")
	}
	if err != nil {
		return errors.Join(err, s.Remove())
	}
	return nil
}

func (s systemd) installed() bool {
	_, err := os.Lstat(s.path(".timer"))
	return err == nil
}

func (s systemd) Remove() error {
	var errs []error
	if s.installed() {
		errs = append(errs, s.run.must("", "systemctl", "--user", "disable", "--now", s.unit+".timer"))
	}
	removed := false
	for _, suffix := range []string{".timer", ".service"} {
		switch err := os.Remove(s.path(suffix)); {
		case err == nil:
			removed = true
		case !errors.Is(err, fs.ErrNotExist):
			errs = append(errs, err)
		}
	}
	if removed {
		errs = append(errs, s.run.must("", "systemctl", "--user", "daemon-reload"))
	}
	return errors.Join(errs...)
}

func (s systemd) Status() (Status, error) {
	if !s.installed() {
		return Status{}, nil
	}
	data, err := os.ReadFile(s.path(".service"))
	if err != nil {
		return Status{}, err
	}
	_, stderr, err := s.run("", "systemctl", "--user", "is-active", s.unit+".timer")
	if _, exited := exitCodeOf(err); err != nil && !exited {
		return Status{}, commandError(err, stderr, "systemctl", "--user", "is-active", s.unit+".timer")
	}
	status := Status{Installed: err == nil}
	for line := range strings.Lines(string(data)) {
		if command, ok := strings.CutPrefix(line, "ExecStart="); ok {
			status.Exe = systemdUnquoteFirst(command)
		}
	}
	return status, nil
}

func systemdUnits(j Job) (service, timer string) {
	command := []string{`"` + systemdEscaper.Replace(j.Exe) + `"`}
	for _, arg := range j.args() {
		// Unlike the program, arguments also have $ variables expanded.
		command = append(command, `"`+strings.ReplaceAll(systemdEscaper.Replace(arg), "$", "$$")+`"`)
	}
	service = "[Unit]\nDescription=ClaudeMate cleanup\n\n" +
		"[Service]\nType=oneshot\nExecStart=" + strings.Join(command, " ") + "\n"

	day := ""
	if j.When.Weekly {
		day = time.Weekday(j.When.Weekday).String()[:3] + " "
	}
	timer = fmt.Sprintf("[Unit]\nDescription=ClaudeMate cleanup schedule\n\n"+
		"[Timer]\nOnCalendar=%s*-*-* %02d:%02d:00\nPersistent=true\n\n"+
		"[Install]\nWantedBy=timers.target\n", day, j.When.Hour, j.When.Minute)
	return service, timer
}

// systemd expands % specifiers even inside quotes.
var (
	systemdEscaper   = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`)
	systemdUnescaper = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `%%`, `%`)
)

// systemdUnquoteFirst reads back the program from an ExecStart value.
func systemdUnquoteFirst(command string) string {
	command = strings.TrimPrefix(command, `"`)
	for i := 0; i < len(command); i++ {
		switch command[i] {
		case '\\':
			i++
		case '"':
			return systemdUnescaper.Replace(command[:i])
		}
	}
	return ""
}
