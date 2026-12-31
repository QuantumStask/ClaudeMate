package schedule

import (
	"encoding/xml"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTaskXML(t *testing.T) {
	j := testJob()
	j.Exe, j.ClaudeDir, j.Home = `C:\R&D tools\claudemate.exe`, `C:\Users\An Nguyễn\.claude`, `C:\data`
	definition := taskXML(j, `PC\An Nguyễn`, time.Date(2026, 12, 29, 22, 0, 0, 0, time.Local))
	var task struct {
		Start     string `xml:"Triggers>CalendarTrigger>StartBoundary"`
		User      string `xml:"Principals>Principal>UserId"`
		Logon     string `xml:"Principals>Principal>LogonType"`
		Level     string `xml:"Principals>Principal>RunLevel"`
		Missed    bool   `xml:"Settings>StartWhenAvailable"`
		OnBattery bool   `xml:"Settings>DisallowStartIfOnBatteries"`
		Instances string `xml:"Settings>MultipleInstancesPolicy"`
		Command   string `xml:"Actions>Exec>Command"`
		Arguments string `xml:"Actions>Exec>Arguments"`
	}
	// encoding/xml only reads UTF-8, and the string is UTF-8 until it is written.
	if err := xml.Unmarshal([]byte(strings.Replace(definition, "UTF-16", "UTF-8", 1)), &task); err != nil {
		t.Fatal(err)
	}
	if task.Start != "2026-12-30T12:05:00" || task.User != `PC\An Nguyễn` {
		t.Errorf("got %+v", task)
	}
	if task.Logon != "InteractiveToken" || task.Level != "LeastPrivilege" || !task.Missed || task.OnBattery || task.Instances != "IgnoreNew" {
		t.Errorf("got %+v", task)
	}
	if task.Command != j.Exe || task.Arguments != `clean --claude-dir "C:\Users\An Nguyễn\.claude" --home C:\data` {
		t.Errorf("got %q %q", task.Command, task.Arguments)
	}
	if !strings.Contains(definition, "<ScheduleByDay>") {
		t.Error("daily trigger is missing")
	}
	j.When.Weekly, j.When.Weekday = true, 6
	if !strings.Contains(taskXML(j, "u", time.Now()), "<DaysOfWeek><Saturday /></DaysOfWeek>") {
		t.Error("weekly trigger is missing")
	}
}

func TestWindowsQuote(t *testing.T) {
	for in, want := range map[string]string{`C:\a`: `C:\a`, `C:\a b`: `"C:\a b"`, `C:\a b\`: `"C:\a b\\"`} {
		if got := windowsQuote(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestTaskCommands(t *testing.T) {
	definition := ""
	f := &fakeRunner{}
	f.reply = func(command string) (string, string, error) {
		args := strings.Fields(command)
		switch args[1] {
		case "/create":
			path := strings.TrimSuffix(command[strings.Index(command, "/xml ")+5:], " /f")
			data, err := os.ReadFile(path)
			if err != nil || len(data) < 4 || string(data[:4]) != "\xff\xfe<\x00" {
				t.Errorf("not a UTF-16LE file with a mark: %q, %v", data[:min(4, len(data))], err)
			}
			definition = taskXML(testJob(), "u", time.Now())
		case "/delete":
			definition = ""
		case "/query":
			if definition == "" {
				if !strings.HasSuffix(command, " /hresult") {
					return "", "LỖI", exitCode(1)
				}
				return "", "LỖI", exitCode(taskNotFound)
			}
		}
		return definition, "", nil
	}
	s := taskScheduler{run: f.run, name: "Test", user: "u"}
	checkInstallTwice(t, s, testJob())
	if f.count("schtasks /create /tn Test /xml ") != 2 || f.count("schtasks /delete /tn Test /f") != 1 {
		t.Errorf("got %q", f.calls)
	}
}

func TestTaskStatusSurvivesCodePage(t *testing.T) {
	j := testJob()
	j.Exe = `C:\Users\An Nguyễn\100%\claudemate.exe`
	garbled := strings.ReplaceAll(taskXML(j, "u", time.Now()), "ễ", "?")
	f := &fakeRunner{reply: func(string) (string, string, error) { return garbled, "", nil }}
	status, err := taskScheduler{run: f.run, name: "x"}.Status()
	if err != nil || status.Exe != j.Exe {
		t.Fatalf("got %+v, %v", status, err)
	}
	garbled = "<Task></Task>"
	if status, err := (taskScheduler{run: f.run, name: "x"}).Status(); err != nil || !status.Installed || status.Exe != "" {
		t.Fatalf("got %+v, %v", status, err)
	}
}

func TestTaskUnknownStateIsAnError(t *testing.T) {
	const accessDenied = 0x80070005
	for _, want := range []error{errKilled, exitCode(1), exitCode(accessDenied)} {
		f := &fakeRunner{reply: func(string) (string, string, error) { return "", "", want }}
		s := taskScheduler{run: f.run, name: "x"}
		if err := s.Remove(); !errors.Is(err, want) {
			t.Errorf("remove: got %v, want %v", err, want)
		}
		if _, err := s.Status(); !errors.Is(err, want) {
			t.Errorf("status: got %v, want %v", err, want)
		}
	}
}
