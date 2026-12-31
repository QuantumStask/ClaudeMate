package schedule

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf16"
)

// taskName gets the user's SID appended, because task names are shared by all
// users of a computer.
const taskName = "ClaudeMateCleanup-"

type taskScheduler struct {
	run  Runner
	name string
	user string // DOMAIN\name of the current user
}

func (t taskScheduler) Install(j Job) error {
	if err := j.validate(); err != nil {
		return err
	}
	f, err := os.CreateTemp("", "claudemate-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(utf16File(taskXML(j, t.user, time.Now())))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return t.run.must("", "schtasks", "/create", "/tn", t.name, "/xml", f.Name(), "/f")
}

// taskNotFound is the HRESULT of ERROR_FILE_NOT_FOUND.
const taskNotFound = 0x80070002

// query returns the task definition. schtasks messages are localised, so only
// the exit code can tell whether the task exists. Without /hresult it is 1 for
// every problem.
func (t taskScheduler) query() (definition string, exists bool, err error) {
	stdout, stderr, err := t.run("", "schtasks", "/query", "/tn", t.name, "/xml", "/hresult")
	if err == nil {
		return stdout, true, nil
	}
	if code, ok := exitCodeOf(err); ok && uint32(code) == taskNotFound {
		return "", false, nil
	}
	return "", false, commandError(err, stderr, "schtasks", "/query", "/tn", t.name)
}

func (t taskScheduler) Remove() error {
	if _, exists, err := t.query(); err != nil || !exists {
		return err
	}
	return t.run.must("", "schtasks", "/delete", "/tn", t.name, "/f")
}

func (t taskScheduler) Status() (Status, error) {
	definition, exists, err := t.query()
	if err != nil || !exists {
		return Status{}, err
	}
	// The output uses the console code page, which can replace letters in the
	// real command. Source holds an ASCII copy of the path.
	_, rest, _ := strings.Cut(definition, "<Source>")
	source, _, found := strings.Cut(rest, "</Source>")
	exe, err := url.QueryUnescape(source)
	if !found || err != nil {
		exe = ""
	}
	return Status{Installed: true, Exe: exe}, nil
}

func taskXML(j Job, user string, now time.Time) string {
	args := make([]string, 0, 5)
	for _, arg := range j.args() {
		args = append(args, windowsQuote(arg))
	}
	every := "<ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay>"
	if j.When.Weekly {
		every = fmt.Sprintf("<ScheduleByWeek><WeeksInterval>1</WeeksInterval><DaysOfWeek><%s /></DaysOfWeek></ScheduleByWeek>",
			time.Weekday(j.When.Weekday))
	}
	// StartBoundary is local time without a zone. A start in the past could count
	// as a missed run, so use the next one. UTC keeps clock changes out of it.
	wallClock := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
	start := Next(j.When, wallClock)
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Source>` + url.QueryEscape(j.Exe) + `</Source>
    <Description>Moves old Claude Code sessions to the ClaudeMate trash.</Description>
  </RegistrationInfo>
  <Triggers>
    <CalendarTrigger>
      <StartBoundary>` + start.Format("2006-01-02T15:04:05") + `</StartBoundary>
      ` + every + `
    </CalendarTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + xmlText(user) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <Enabled>true</Enabled>
    <ExecutionTimeLimit>PT1H</ExecutionTimeLimit>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlText(j.Exe) + `</Command>
      <Arguments>` + xmlText(strings.Join(args, " ")) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// windowsQuote quotes one argument. Windows paths cannot contain double quotes,
// but a trailing backslash would escape the closing one.
func windowsQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t") {
		return s
	}
	trailing := len(s) - len(strings.TrimRight(s, `\`))
	return `"` + s + strings.Repeat(`\`, trailing) + `"`
}

// utf16File encodes s as UTF-16LE with a byte order mark, which schtasks needs.
func utf16File(s string) []byte {
	data := []byte{0xff, 0xfe}
	for _, unit := range utf16.Encode([]rune(s)) {
		data = binary.LittleEndian.AppendUint16(data, unit)
	}
	return data
}
