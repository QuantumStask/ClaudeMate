package schedule

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// fakeCron keeps a crontab in memory.
func fakeCron(table *string) (cron, *fakeRunner) {
	f := &fakeRunner{}
	f.reply = func(command string) (string, string, error) {
		switch command {
		case "crontab -l":
			if *table == "" {
				return "", "no crontab for user", exitCode(1)
			}
			return *table, "", nil
		case "crontab -r":
			*table = ""
		case "crontab -":
			*table = f.stdin[len(f.stdin)-1]
		}
		return "", "", nil
	}
	return cron{run: f.run, marker: cronMarker}, f
}

func TestCronKeepsOtherLines(t *testing.T) {
	const others = "# my jobs\n0 1 * * * /usr/bin/backup 'a b' # claudemate-cleanup-not\n"
	table := others
	c, _ := fakeCron(&table)
	checkInstallTwice(t, c, testJob())
	if table != others {
		t.Fatalf("got:\n%s\nwant:\n%s", table, others)
	}
	if err := c.Install(testJob()); err != nil {
		t.Fatal(err)
	}
	if err := c.Install(testJob()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(table, others) || strings.Count(table, "\n") != 3 {
		t.Fatalf("got:\n%s", table)
	}
}

func TestCronEmptyTable(t *testing.T) {
	table := ""
	c, _ := fakeCron(&table)
	checkInstallTwice(t, c, testJob())
	if table != "" {
		t.Fatalf("got %q", table)
	}
}

func TestCronEmptyMessages(t *testing.T) {
	for stderr, wantErr := range map[string]bool{
		"no crontab for bob": false,
		"crontab: can't open 'bob': No such file or directory": false,
		"crontab: can't open 'bob': Permission denied":         true,
		"": true,
	} {
		f := &fakeRunner{reply: func(string) (string, string, error) { return "", stderr, exitCode(1) }}
		if _, err := (cron{run: f.run}).read(); (err != nil) != wantErr {
			t.Errorf("%q: got %v", stderr, err)
		}
	}
}

func TestCronAbortsOnReadError(t *testing.T) {
	f := &fakeRunner{reply: func(string) (string, string, error) { return "", "permission denied", exitCode(1) }}
	c := cron{run: f.run, marker: cronMarker}
	if err := c.Install(testJob()); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("install: got %v", err)
	}
	if err := c.Remove(); err == nil {
		t.Error("remove succeeded")
	}
	if len(f.calls) != 2 || f.count("crontab -l") != 2 {
		t.Errorf("crontab was written: %q", f.calls)
	}
}

func TestCronLine(t *testing.T) {
	c := cron{marker: cronMarker}
	j := testJob()
	if line := c.line(j); !strings.HasPrefix(line, "5 12 * * * '") {
		t.Errorf("daily: got %q", line)
	}
	j.When.Weekly = true
	line := c.line(j)
	if !strings.HasPrefix(line, "5 12 * * 0 '") {
		t.Errorf("weekly: got %q", line)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// Do what cron does with the rest of the line, but print the arguments.
	command := strings.TrimPrefix(line, "5 12 * * 0 ")
	if strings.Contains(strings.ReplaceAll(command, `\%`, ""), "%") {
		t.Fatalf("unescaped %% in %q", command)
	}
	command = strings.ReplaceAll(command, `\%`, "%")
	command = strings.Replace(command, ">/dev/null 2>&1", "", 1)
	out, err := exec.Command("sh", "-c", `printf '%s\n' `+command).Output()
	want := strings.Join(append([]string{j.Exe}, j.args()...), "\n") + "\n"
	if err != nil || string(out) != want {
		t.Errorf("sh sees %q, %v; want %q", out, err, want)
	}
}
