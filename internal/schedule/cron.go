package schedule

import (
	"errors"
	"fmt"
	"strings"
)

const cronMarker = "# claudemate-cleanup"

var errCronDenied = errors.New("this user is not allowed to use cron")

type cron struct {
	run    Runner
	marker string
}

// read returns the crontab lines of the user. Any doubt is an error, because
// writing back an incomplete list would delete the user's other jobs.
func (c cron) read() ([]string, error) {
	stdout, stderr, err := c.run("", "crontab", "-l")
	if err != nil {
		switch {
		case strings.Contains(stderr, "no crontab for"),
			// BusyBox names the missing file instead.
			strings.HasPrefix(stderr, "crontab: can't open") && strings.Contains(stderr, "No such file or directory"):
			return nil, nil
		case strings.Contains(stderr, "not allowed to use this program"),
			strings.Contains(stderr, "because of pam configuration"):
			return nil, errCronDenied
		}
		return nil, commandError(err, stderr, "crontab", "-l")
	}
	var lines []string
	for line := range strings.Lines(stdout) {
		lines = append(lines, strings.TrimSuffix(line, "\n"))
	}
	return lines, nil
}

func (c cron) write(lines []string) error {
	return c.run.must(strings.Join(lines, "\n")+"\n", "crontab", "-")
}

func (c cron) isOurs(line string) bool { return strings.HasSuffix(line, " "+c.marker) }

func (c cron) without(lines []string) []string {
	var others []string
	for _, line := range lines {
		if !c.isOurs(line) {
			others = append(others, line)
		}
	}
	return others
}

func (c cron) Install(j Job) error {
	if err := j.validate(); err != nil {
		return err
	}
	lines, err := c.read()
	if err != nil {
		return err
	}
	return c.write(append(c.without(lines), c.line(j)))
}

func (c cron) Remove() error {
	lines, err := c.read()
	if err != nil {
		return err
	}
	others := c.without(lines)
	if len(others) == len(lines) {
		return nil
	}
	if len(others) == 0 {
		return c.run.must("", "crontab", "-r")
	}
	return c.write(others)
}

func (c cron) Status() (Status, error) {
	lines, err := c.read()
	if err != nil {
		return Status{}, err
	}
	for _, line := range lines {
		if c.isOurs(line) {
			return Status{Installed: true, Exe: cronExe(line)}, nil
		}
	}
	return Status{}, nil
}

func (c cron) line(j Job) string {
	weekday := "*"
	if j.When.Weekly {
		weekday = fmt.Sprint(j.When.Weekday)
	}
	command := make([]string, 0, 6)
	for _, arg := range append([]string{j.Exe}, j.args()...) {
		command = append(command, cronQuote(arg))
	}
	return fmt.Sprintf("%d %d * * %s %s >/dev/null 2>&1 %s",
		j.When.Minute, j.When.Hour, weekday, strings.Join(command, " "), c.marker)
}

// cronQuote quotes for sh, then escapes %, which cron itself turns into a
// newline. cron removes that backslash before sh sees the line.
func cronQuote(s string) string {
	quoted := "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	return strings.ReplaceAll(quoted, "%", `\%`)
}

func cronExe(line string) string {
	_, rest, ok := strings.Cut(line, " '")
	if !ok {
		return ""
	}
	exe, _, _ := strings.Cut(rest, "' 'clean'")
	return strings.ReplaceAll(strings.ReplaceAll(exe, `\%`, "%"), `'\''`, "'")
}
