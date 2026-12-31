package schedule

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

const launchdLabel = "com.quantumstask.claudemate.cleanup"

// unloadPoll is a variable so that tests do not wait.
var unloadPoll = 100 * time.Millisecond

type launchd struct {
	run    Runner
	label  string
	agents string // the LaunchAgents directory
	uid    int
}

func (l launchd) plistPath() string { return filepath.Join(l.agents, l.label+".plist") }
func (l launchd) domain() string    { return fmt.Sprintf("gui/%d", l.uid) }
func (l launchd) target() string    { return l.domain() + "/" + l.label }

func (l launchd) Install(j Job) error {
	if err := j.validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(l.agents, 0o755); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(l.plistPath(), launchdPlist(l.label, j), 0o644); err != nil {
		return err
	}
	if err := l.unload(); err != nil {
		return err
	}
	if err := l.run.must("", "launchctl", "bootstrap", l.domain(), l.plistPath()); err != nil {
		return errors.Join(err, os.Remove(l.plistPath()))
	}
	return nil
}

func (l launchd) Remove() error {
	if err := l.unload(); err != nil {
		return err
	}
	if err := os.Remove(l.plistPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Exit codes of "launchctl print" for something that does not exist.
const (
	launchdNoDomain  = 112
	launchdNoService = 113
)

func (l launchd) loaded() (bool, error) {
	_, stderr, err := l.run("", "launchctl", "print", l.target())
	if err == nil {
		return true, nil
	}
	if code, ok := exitCodeOf(err); ok && (code == launchdNoDomain || code == launchdNoService) {
		return false, nil
	}
	return false, commandError(err, stderr, "launchctl", "print", l.target())
}

func (l launchd) unload() error {
	if loaded, err := l.loaded(); err != nil || !loaded {
		return err
	}
	bootoutErr := l.run.must("", "launchctl", "bootout", l.target())
	// bootout returns before the job is gone, and bootstrap fails until then.
	for range 50 {
		if loaded, err := l.loaded(); err != nil || !loaded {
			return err
		}
		time.Sleep(unloadPoll)
	}
	return errors.Join(bootoutErr, fmt.Errorf("launchd still runs %s", l.label))
}

func (l launchd) Status() (Status, error) {
	loaded, err := l.loaded()
	if err != nil || !loaded {
		return Status{}, err
	}
	data, err := os.ReadFile(l.plistPath())
	if err != nil {
		return Status{}, err
	}
	var plist struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(data, &plist); err != nil {
		return Status{}, fmt.Errorf("%s: %w", l.plistPath(), err)
	}
	status := Status{Installed: true}
	if len(plist.Args) > 0 {
		status.Exe = plist.Args[0]
	}
	return status, nil
}

func launchdPlist(label string, j Job) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + xmlText(label) + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, arg := range append([]string{j.Exe}, j.args()...) {
		b.WriteString("\t\t<string>" + xmlText(arg) + "</string>\n")
	}
	b.WriteString(`	</array>
	<key>ProcessType</key>
	<string>Background</string>
	<key>StartCalendarInterval</key>
	<dict>
`)
	integer := func(key string, value int) {
		fmt.Fprintf(&b, "\t\t<key>%s</key>\n\t\t<integer>%d</integer>\n", key, value)
	}
	if j.When.Weekly {
		integer("Weekday", j.When.Weekday)
	}
	integer("Hour", j.When.Hour)
	integer("Minute", j.When.Minute)
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return []byte(b.String())
}

func xmlText(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s)) // a bytes.Buffer never fails
	return b.String()
}
