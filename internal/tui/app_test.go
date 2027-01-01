package tui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
)

const day = 24 * time.Hour

type fakeScheduler struct {
	status             schedule.Status
	installs, removals int
	job                schedule.Job
	err                error
}

func (f *fakeScheduler) Install(j schedule.Job) error {
	f.installs++
	if f.err != nil {
		return f.err
	}
	f.job, f.status = j, schedule.Status{Installed: true, Exe: j.Exe}
	return nil
}

func (f *fakeScheduler) Remove() error {
	f.removals++
	f.status = schedule.Status{}
	return nil
}

func (f *fakeScheduler) Status() (schedule.Status, error) { return f.status, nil }

func newDeps(t *testing.T) (Deps, *fakeScheduler) {
	t.Helper()
	exe, err := filepath.Abs("claudemate") // outside the temporary directory
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeScheduler{}
	d := Deps{Version: "1.2.3", Home: t.TempDir(), Exe: exe, Dir: claudedir.Dir{Root: t.TempDir()}, Scheduler: f, Now: time.Now}
	return d, f
}

func sessionID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// addSession creates a transcript that was last used age ago.
func addSession(t *testing.T, d Deps, n int, project string, age time.Duration) string {
	t.Helper()
	path := filepath.Join(d.Dir.Root, "projects", "-"+project, sessionID(n)+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"content":"hi"}}`, "/work/"+project)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	return path
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// driver runs the app without a terminal and executes its commands in turn.
type driver struct {
	t    *testing.T
	app  *app
	quit bool
}

func start(t *testing.T, d Deps) *driver {
	t.Helper()
	dr := &driver{t: t, app: newApp(d)}
	dr.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	dr.exec(dr.app.Init())
	return dr
}

func (d *driver) send(msg tea.Msg) {
	_, cmd := d.app.Update(msg)
	d.exec(cmd)
}

func (d *driver) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.QuitMsg:
		d.quit = true
	case tea.BatchMsg:
		for _, c := range msg {
			d.exec(c)
		}
	default:
		d.send(msg)
	}
}

func keyMsg(name string) tea.KeyPressMsg {
	switch name {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

func (d *driver) press(keys ...string) {
	for _, k := range keys {
		d.send(keyMsg(k))
	}
}

func (d *driver) view() string { return ansi.Strip(d.app.View().Content) }

func (d *driver) want(parts ...string) {
	d.t.Helper()
	for _, part := range parts {
		if !strings.Contains(d.view(), part) {
			d.t.Fatalf("no %q in:\n%s", part, d.view())
		}
	}
}

// wantWrapped finds text that the frame may break anywhere, such as a path in
// the temporary directory, whose length differs between runs.
func (d *driver) wantWrapped(part string) {
	d.t.Helper()
	unwrap := strings.NewReplacer("│", "", " ", "", "\n", "")
	var panel strings.Builder
	for line := range strings.Lines(d.view()) {
		if _, right, ok := strings.Cut(line, "││"); ok { // leave out the sidebar
			line = right
		}
		panel.WriteString(line)
	}
	if !strings.Contains(unwrap.Replace(panel.String()), unwrap.Replace(part)) {
		d.t.Fatalf("no %q in:\n%s", part, d.view())
	}
}

func (d *driver) wantNot(part string) {
	d.t.Helper()
	if strings.Contains(d.view(), part) {
		d.t.Fatalf("unexpected %q in:\n%s", part, d.view())
	}
}

func TestNavigation(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.want("› 🏠 Overview", "Author     QuantumStask")
	dr.press("enter") // the overview has nothing to open
	dr.press("down", "down")
	dr.want("› 📦 Trash", "Trash is empty", "enter open")
	dr.press("enter")
	dr.want("› 📦 Trash", "D delete all")
	dr.press("esc")
	dr.want("› 📦 Trash", "enter open")
	dr.press("?")
	dr.want("HELP", "put the session back")
	dr.press("q") // only closes the help
	dr.want("Trash is empty")
	if dr.quit {
		t.Fatal("quit too early")
	}
	dr.press("q")
	if !dr.quit {
		t.Fatal("q did not quit")
	}
}

func TestCtrlCQuitsDuringQuestion(t *testing.T) {
	d, _ := newDeps(t)
	addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.press("down", "enter", "r", "ctrl+c")
	if !dr.quit {
		t.Fatal("ctrl+c did not quit")
	}
}

func TestNarrowTerminal(t *testing.T) {
	d, f := newDeps(t)
	f.status = schedule.Status{Installed: true, Exe: "/another/place/claudemate"}
	addSession(t, d, 1, strings.Repeat("宽", 30), 20*day)
	addSession(t, d, 2, "b", 20*day)
	dr := start(t, d)
	check := func(name string) {
		t.Helper()
		for _, width := range []int{1, 7, 12, 13, 40, 60, 79, 80, 200} {
			dr.send(tea.WindowSizeMsg{Width: width, Height: 20})
			if got := strings.Count(dr.view(), "\n") + 1; width >= 40 && got > 20 {
				t.Errorf("%s at width %d: %d lines", name, width, got)
			}
			for line := range strings.Lines(dr.view()) {
				if got := ansi.StringWidth(strings.TrimSuffix(line, "\n")); got > width {
					t.Errorf("%s at width %d: line takes %d: %q", name, width, got, line)
				}
			}
		}
	}
	check("overview")
	dr.press("?")
	check("help")
	dr.press("x", "down", "enter")
	check("cleanup")
	dr.press("p")
	check("preview")
	dr.press("esc", "r")
	check("question")
	dr.press("y", "esc", "down", "enter")
	check("trash")
	dr.press("esc", "down", "enter")
	check("statusline")
}

func TestSmallTerminalKeepsSelectionAndQuestion(t *testing.T) {
	d, _ := newDeps(t)
	addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.send(tea.WindowSizeMsg{Width: 80, Height: 12})
	dr.press("down", "enter")
	for _, name := range []string{"Older than", "Empty sessions", "Missing projects", "Debug and", "Clean automatically", "Keep in trash"} {
		dr.want("› " + name)
		dr.press("down")
	}
	dr.press("r")
	dr.want("to trash? y/n")
}

func TestBackgroundChangesColors(t *testing.T) {
	t.Cleanup(func() { setBackground(true) })
	d, _ := newDeps(t)
	dr := start(t, d)
	dark := dr.app.View().Content
	dr.send(tea.BackgroundColorMsg{Color: color.White})
	if dr.app.View().Content == dark {
		t.Error("a light terminal gets the colors for a dark one")
	}
}

func TestPlaceIconsTakeTwoCells(t *testing.T) {
	for _, p := range places {
		if ansi.StringWidth(p.icon) != 2 || len([]rune(p.icon)) != 1 {
			t.Errorf("%s: icon takes %d cells", p.name, ansi.StringWidth(p.icon))
		}
	}
}

func TestBrokenConfigIsShown(t *testing.T) {
	d, _ := newDeps(t)
	if err := os.WriteFile(filepath.Join(d.Home, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr := start(t, d)
	dr.wantWrapped("config.json")
	dr.press("down", "enter", "space", "s")
	dr.wantWrapped("config.json")
	if data, _ := os.ReadFile(filepath.Join(d.Home, "config.json")); string(data) != "{" {
		t.Fatalf("the file was replaced: %s", data)
	}
}

func saveConfig(t *testing.T, d Deps, change func(*config.Config)) {
	t.Helper()
	if err := updateConfig(d.Home, change); err != nil {
		t.Fatal(err)
	}
}

func loadConfig(t *testing.T, d Deps) config.Config {
	t.Helper()
	c, err := config.Load(d.Home)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
