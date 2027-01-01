package config

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLoadMissingReturnsDefault(t *testing.T) {
	c, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wantCleanup := Cleanup{OldSessions: true, OldDays: 14, EmptySessions: true, AuxFiles: true, TrashDays: 7}
	if c.Cleanup != wantCleanup {
		t.Errorf("cleanup: got %+v", c.Cleanup)
	}
	if c.Schedule != (Schedule{Hour: 12}) {
		t.Errorf("schedule: got %+v", c.Schedule)
	}
	if c.Statusline.Preset != "developer" || c.Statusline.Separator != " │ " {
		t.Errorf("statusline: got %+v", c.Statusline)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	home := t.TempDir()
	want := Default()
	want.Cleanup.OldDays = 30
	want.Schedule = Schedule{Enabled: true, Weekly: true, Weekday: 6, Hour: 23, Minute: 59}
	want.Statusline.Components = want.Statusline.Components[3:5]
	if err := Save(home, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	tests := map[string]struct{ data, want string }{
		"broken json":     {`{`, "config.json"},
		"zero old days":   {`{"cleanup":{"old_days":0}}`, "cleanup.old_days"},
		"zero trash days": {`{"cleanup":{"trash_days":0}}`, "cleanup.trash_days"},
		"hour":            {`{"schedule":{"hour":24}}`, "schedule.hour"},
		"minute":          {`{"schedule":{"minute":60}}`, "schedule.minute"},
		"weekday":         {`{"schedule":{"weekday":7}}`, "schedule.weekday"},
		"newer version":   {`{"version":2}`, "version"},
		"line":            {`{"statusline":{"components":[{"id":"model","line":3,"color":"red"}]}}`, ".line"},
		"id":              {`{"statusline":{"components":[{"id":"nope","line":1,"color":"red"}]}}`, ".id"},
		"color":           {`{"statusline":{"components":[{"id":"model","line":1,"color":"pink"}]}}`, ".color"},
		"duplicate":       {`{"statusline":{"components":[{"id":"model","line":1,"color":"red"},{"id":"model","line":1,"color":"red"}]}}`, "components[1].id: duplicate"},
		"preset":          {`{"statusline":{"preset":"nope"}}`, "statusline.preset"},
		"unknown key":     {`{"cleanup":{"old_dayz":90}}`, "old_dayz"},
		"trailing data":   {`{} {}`, "unexpected data"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			if err := os.WriteFile(Path(home), []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(home)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error with %q", err, tt.want)
			}
		})
	}
}

func TestPresetsListEveryComponent(t *testing.T) {
	want := map[string]string{
		"minimal":   "model directory git_branch",
		"developer": "model directory git_branch context lines pr",
		"usage":     "model git_branch context cost limit_5h limit_7d",
		"full":      strings.Join(ComponentIDs, " "),
	}
	for name, ids := range want {
		components, ok := Preset(name)
		if !ok || len(components) != len(ComponentIDs) {
			t.Fatalf("%s: got %d components", name, len(components))
		}
		var enabled []string
		for _, c := range components {
			wantLine := 1
			if strings.HasPrefix(c.ID, "limit_") || name == "full" && c.ID == "context" {
				wantLine = 2
			}
			if isPercent := slices.Contains([]string{"context", "limit_5h", "limit_7d"}, c.ID); c.Bar != isPercent || (c.Color == "auto") != isPercent {
				t.Errorf("%s: %s has bar %v and color %s", name, c.ID, c.Bar, c.Color)
			}
			if c.Line != wantLine {
				t.Errorf("%s: %s is on line %d, want %d", name, c.ID, c.Line, wantLine)
			}
			if c.Enabled {
				enabled = append(enabled, c.ID)
			}
		}
		if got := strings.Join(enabled, " "); got != ids {
			t.Errorf("%s: got %q, want %q", name, got, ids)
		}
	}
	if _, ok := Preset("nope"); ok {
		t.Error("unknown preset was accepted")
	}
}

func TestLoadUsesPresetWithoutComponents(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(Path(home), []byte(`{"statusline":{"preset":"usage"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(home)
	want, _ := Preset("usage")
	if err != nil || !reflect.DeepEqual(c.Statusline.Components, want) {
		t.Fatalf("got %+v, %v", c.Statusline, err)
	}
}

func TestLoadOlderFileKeepsItsLook(t *testing.T) {
	home := t.TempDir()
	const older = `{"version":1,"statusline":{"preset":"usage","separator":" │ ","components":[{"id":"limit_5h","enabled":true,"line":1,"color":"gray"}]}}`
	if err := os.WriteFile(Path(home), []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(home)
	if err != nil || c.Statusline.Icons || c.Statusline.Components[0].Bar {
		t.Fatalf("got %+v, %v", c.Statusline, err)
	}
	if !Default().Statusline.Icons {
		t.Error("new settings have no icons")
	}
}
