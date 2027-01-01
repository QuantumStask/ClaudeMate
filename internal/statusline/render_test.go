package statusline

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

func preset(t *testing.T, name string) config.Statusline {
	t.Helper()
	components, ok := config.Preset(name)
	if !ok {
		t.Fatalf("no preset %q", name)
	}
	return config.Statusline{Preset: name, Separator: " │ ", Components: components}
}

func TestRenderPresets(t *testing.T) {
	for name, want := range map[string]string{
		"minimal":   "Opus │ ClaudeMate │ main",
		"developer": "Opus │ ClaudeMate │ main │ ctx ████░░░░░░ 42% │ +12 -3 │ PR #7",
		"usage":     "Opus │ main │ ctx ████░░░░░░ 42% │ $1.25\n5h ██████░░░░ 62% 2h10m │ 7d ██░░░░░░░░ 18% 4d",
		"full":      "Opus │ ClaudeMate │ main │ +12 -3 │ PR #7 │ $1.25\nctx ████░░░░░░ 42% │ 5h ██████░░░░ 62% 2h10m │ 7d ██░░░░░░░░ 18% 4d",
	} {
		if got := ansi.Strip(Render(Sample(), preset(t, name), 0, SampleTime)); got != want {
			t.Errorf("%s:\ngot  %q\nwant %q", name, got, want)
		}
	}
}

func TestRenderColorsAndOrder(t *testing.T) {
	c := config.Statusline{Separator: " | ", Components: []config.Component{
		{ID: "cost", Enabled: true, Line: 1, Color: "default"},
		{ID: "model", Enabled: true, Line: 1, Color: "red"},
		{ID: "pr", Enabled: false, Line: 1, Color: "red"},
	}}
	want := "$1.25\x1b[90m | \x1b[0m\x1b[31mOpus\x1b[0m"
	if got := Render(Sample(), c, 0, SampleTime); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderHidesMissing(t *testing.T) {
	if got := ansi.Strip(Render(Input{Model: ptr("Opus")}, preset(t, "full"), 0, SampleTime)); got != "Opus" {
		t.Errorf("got %q", got)
	}
	if got := Render(Input{}, preset(t, "full"), 80, SampleTime); got != "" {
		t.Errorf("got %q", got)
	}
	// Only the second line has data.
	if got := ansi.Strip(Render(Input{ContextPercent: ptr(0.0)}, preset(t, "full"), 0, SampleTime)); got != "ctx ░░░░░░░░░░ 0%" {
		t.Errorf("got %q", got)
	}
}

func TestRenderStripsControl(t *testing.T) {
	in := Input{Model: ptr("a\x1b]0;x\x07b\nc")}
	c := preset(t, "minimal")
	c.Separator = "\n"
	got := Render(in, c, 0, SampleTime)
	if strings.Contains(got, "\n") || strings.Count(got, "\x1b") != 2 || ansi.Strip(got) != "a]0;xbc" {
		t.Errorf("got %q", got)
	}
}

func TestRenderWidth(t *testing.T) {
	long := Input{Model: ptr(strings.Repeat("a", 50))}
	if got, want := ansi.Strip(Render(long, preset(t, "minimal"), 40, SampleTime)), strings.Repeat("a", 35)+"…"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	in := Sample()
	in.Model = ptr(strings.Repeat("宽", 30))
	for _, width := range []int{1, 4, 40, 80} {
		for row := range strings.Lines(Render(in, preset(t, "full"), width, SampleTime)) {
			if got := ansi.StringWidth(strings.TrimSuffix(row, "\n")); got > max(width-4, 1) {
				t.Errorf("width %d: row takes %d cells", width, got)
			}
		}
	}
}

func TestRenderIconsFitStandardWidth(t *testing.T) {
	c := preset(t, "full")
	c.Icons = true
	want := "◆ Opus │ ▸ ClaudeMate │ ⎇ main │ ± +12 -3 │ ⇄ PR #7 │ $1.25\n" +
		"◔ ctx ████░░░░░░ 42% │ ◷ 5h ██████░░░░ 62% 2h10m │ ▦ 7d ██░░░░░░░░ 18% 4d"
	if got := ansi.Strip(Render(Sample(), c, 80, SampleTime)); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, id := range config.ComponentIDs {
		for name, set := range map[string]map[string]string{"symbols": symbols, "Nerd Font": nerdFont} {
			if want := map[bool]int{true: 0, false: 1}[id == "cost"]; ansi.StringWidth(set[id]) != want || len([]rune(set[id])) != want {
				t.Errorf("%s: icon of %s is %q", name, id, set[id])
			}
		}
	}
	c.NerdFont = true
	if got := ansi.Strip(Render(Sample(), c, 80, SampleTime)); !strings.HasPrefix(got, "\uf2db Opus │ \uf07b ClaudeMate") {
		t.Errorf("Nerd Font: got %q", got)
	}
}

func TestRenderUsage(t *testing.T) {
	const gray, green, yellow, red = "\x1b[90m", "\x1b[32m", "\x1b[33m", "\x1b[31m"
	for percent, want := range map[float64]struct {
		cells int
		color string
	}{-5: {0, green}, 0: {0, green}, 4: {0, green}, 49.4: {5, green}, 50: {5, yellow}, 79: {8, yellow}, 80: {8, red}, 100: {10, red}, 250: {10, red}} {
		c := config.Component{ID: "limit_5h", Enabled: true, Line: 1, Color: "auto", Bar: true}
		line := config.Statusline{Components: []config.Component{c}}
		got := Render(Input{Limit5h: &percent}, line, 0, SampleTime)
		if full, empty := strings.Count(got, "█"), strings.Count(got, "░"); full != want.cells || full+empty != barCells {
			t.Errorf("%v: %d full and %d empty cells", percent, full, empty)
		}
		if !strings.Contains(got, want.color+fmt.Sprintf(" %.0f%%", percent)) {
			t.Errorf("%v: got %q", percent, got)
		}
		line.Components[0].Color, line.Components[0].Bar = "blue", false
		if got := Render(Input{Limit5h: &percent}, line, 0, SampleTime); got != fmt.Sprintf("\x1b[34m5h %.0f%%\x1b[0m", percent) {
			t.Errorf("%v as text: got %q", percent, got)
		}
	}
}

func TestTimeLeft(t *testing.T) {
	for after, want := range map[time.Duration]string{
		-time.Second: "", 0: "", time.Second: "1m", 59 * time.Minute: "59m", time.Hour: "1h00m",
		4*time.Hour + 59*time.Minute: "4h59m", 24 * time.Hour: "1d", 167 * time.Hour: "6d", 1000 * 24 * time.Hour: "",
	} {
		reset := float64(SampleTime.Add(after).Unix())
		if got := timeLeft(&reset, SampleTime); got != want {
			t.Errorf("%v: got %q, want %q", after, got, want)
		}
	}
	if got := timeLeft(nil, SampleTime); got != "" {
		t.Errorf("unknown: got %q", got)
	}
}
