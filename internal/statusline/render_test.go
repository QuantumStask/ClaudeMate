package statusline

import (
	"strings"
	"testing"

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
		"developer": "Opus │ ClaudeMate │ main │ ctx 42% │ +12 -3 │ PR #7",
		"usage":     "Opus │ ctx 42% │ $1.25 │ 5h 30% │ 7d 12%",
		"full":      "Opus │ ClaudeMate │ main │ +12 -3 │ PR #7\nctx 42% │ $1.25 │ 5h 30% │ 7d 12%",
	} {
		if got := ansi.Strip(Render(Sample(), preset(t, name), 0)); got != want {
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
	if got := Render(Sample(), c, 0); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderHidesMissing(t *testing.T) {
	if got := ansi.Strip(Render(Input{Model: ptr("Opus")}, preset(t, "full"), 0)); got != "Opus" {
		t.Errorf("got %q", got)
	}
	if got := Render(Input{}, preset(t, "full"), 80); got != "" {
		t.Errorf("got %q", got)
	}
	// Only the second line has data.
	if got := ansi.Strip(Render(Input{CostUSD: ptr(2.0)}, preset(t, "full"), 0)); got != "$2.00" {
		t.Errorf("got %q", got)
	}
}

func TestRenderStripsControl(t *testing.T) {
	in := Input{Model: ptr("a\x1b]0;x\x07b\nc")}
	c := preset(t, "minimal")
	c.Separator = "\n"
	got := Render(in, c, 0)
	if strings.Contains(got, "\n") || strings.Count(got, "\x1b") != 2 || ansi.Strip(got) != "a]0;xbc" {
		t.Errorf("got %q", got)
	}
}

func TestRenderWidth(t *testing.T) {
	long := Input{Model: ptr(strings.Repeat("a", 50))}
	if got, want := ansi.Strip(Render(long, preset(t, "minimal"), 40)), strings.Repeat("a", 35)+"…"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	in := Sample()
	in.Model = ptr(strings.Repeat("宽", 30))
	for _, width := range []int{1, 4, 40, 80} {
		for row := range strings.Lines(Render(in, preset(t, "full"), width)) {
			if got := ansi.StringWidth(strings.TrimSuffix(row, "\n")); got > max(width-4, 1) {
				t.Errorf("width %d: row takes %d cells", width, got)
			}
		}
	}
}
