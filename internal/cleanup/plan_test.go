package cleanup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/config"
)

func openSession(t *testing.T, d claudedir.Dir, id string, now time.Time, age time.Duration) {
	t.Helper()
	add(t, d, "sessions/"+id+".json",
		fmt.Sprintf(`{"sessionId":%q,"startedAt":%d}`, id, now.Add(-age).UnixMilli()), now, 0)
}

func TestPlanRules(t *testing.T) {
	present := t.TempDir()
	in := func(cwd string) string {
		return fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"content":"hi"}}`, cwd)
	}
	gone := in(filepath.Join(present, "gone"))
	rules := config.Default().Cleanup
	missing := rules
	missing.MissingProjects = true
	none := config.Cleanup{OldDays: 14, TrashDays: 7}

	tests := map[string]struct {
		data  string
		age   time.Duration
		rules config.Cleanup
		want  string
	}{
		"15 days":              {in(present), 15 * day, rules, "older than 14 days"},
		"13 days":              {in(present), 13 * day, rules, ""},
		"empty, 2 days":        {"", 2 * day, rules, "empty session"},
		"empty, 23 hours":      {"", 23 * time.Hour, rules, ""},
		"project gone, on":     {gone, 2 * day, missing, "missing project"},
		"project gone, off":    {gone, 2 * day, rules, ""},
		"project present":      {in(present), 2 * day, missing, ""},
		"unknown project":      {`{"type":"assistant"}`, 2 * day, missing, ""},
		"every rule off":       {"", 100 * day, none, ""},
		"old wins over empty":  {"", 15 * day, rules, "older than 14 days"},
		"from the future":      {"", -day, rules, ""},
		"project gone, recent": {gone, time.Hour, missing, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			d, now := newDir(t), time.Now()
			add(t, d, transcript(1), tt.data, now, tt.age)
			plan, err := Plan(d, tt.rules, now)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if len(plan) == 1 {
				got = plan[0].Reason
			}
			if got != tt.want || len(plan) > 1 {
				t.Fatalf("got %+v, want reason %q", plan, tt.want)
			}
		})
	}
}

func TestPlanSkipsLive(t *testing.T) {
	d, now := newDir(t), time.Now()
	add(t, d, transcript(1), talk, now, 20*day)
	add(t, d, transcript(2), talk, now, 30*day)
	add(t, d, transcript(3), talk, now, 20*day)
	openSession(t, d, sessionN(1), now, 20*day)
	plan, err := Plan(d, config.Default().Cleanup, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].SessionID != sessionN(2) || plan[1].SessionID != sessionN(3) {
		t.Fatalf("got %+v, want sessions 2 and 3, oldest first", plan)
	}
}

func TestPlanStopsOnBrokenState(t *testing.T) {
	d, now := newDir(t), time.Now()
	add(t, d, transcript(1), talk, now, 20*day)
	add(t, d, "sessions/1.json", "{", now, 0)
	if plan, err := Plan(d, config.Default().Cleanup, now); err == nil || plan != nil {
		t.Fatalf("got %+v, %v", plan, err)
	}
}

func TestPlanAuxFiles(t *testing.T) {
	d, now := newDir(t), time.Now()
	rules := config.Default().Cleanup
	for _, dir := range claudedir.AuxDirs {
		add(t, d, dir+"/new", "1", now, 13*day)
		add(t, d, dir+"/old", "1", now, 15*day)
		add(t, d, dir+"/older", "1", now, 40*day)
	}
	count := func() (n int) {
		t.Helper()
		plan, err := Plan(d, rules, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range plan {
			n += len(c.Paths)
		}
		return n
	}
	if got := count(); got != 6 {
		t.Errorf("got %d files, want 6", got)
	}
	openSession(t, d, sessionN(9), now, 20*day)
	add(t, d, "debug/just-before-start", "1", now, 20*day+30*time.Minute)
	add(t, d, "debug/long-before-start", "1", now, 20*day+2*time.Hour)
	if got := count(); got != 4 {
		t.Errorf("with an open session: got %d files, want 4", got)
	}
	plan, _ := Plan(d, rules, now)
	if len(plan) != 3 {
		t.Fatalf("got %d candidates, want one per directory", len(plan))
	}
	for _, c := range plan {
		if c.Reason == "old debug files" && (c.Size != 2 || now.Sub(c.Modified).Round(time.Hour) != 20*day+2*time.Hour) {
			t.Errorf("got %+v", c)
		}
	}
	if err := os.WriteFile(filepath.Join(d.Root, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.RemoveAll(filepath.Join(d.Root, "debug")), os.Rename(filepath.Join(d.Root, "x"), filepath.Join(d.Root, "debug"))); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != 2 {
		t.Errorf("with a file named debug: got %d files, want 2", got)
	}
	rules.AuxFiles = false
	if got := count(); got != 0 {
		t.Errorf("with the rule off: got %d files, want 0", got)
	}
}

func TestIsMissingNeedsCertainty(t *testing.T) {
	dir := t.TempDir()
	if !isMissing(filepath.Join(dir, "gone")) {
		t.Error("a deleted directory is not missing")
	}
	for _, path := range []string{dir, "", "relative", filepath.Join(dir, "bad\x00name")} {
		if isMissing(path) {
			t.Errorf("%q is missing", path)
		}
	}
}

func TestPlanNeverTouchesProtected(t *testing.T) {
	d, now := newDir(t), time.Now()
	for _, rel := range []string{
		"projects/-p/memory/MEMORY.md", "projects/-p/notes.jsonl", "settings.json", ".credentials.json",
		"plugins/a/b.json", "skills/a/SKILL.md", "agents/a.md", "agent-memory/a", "jobs/a", "daemon/a",
		"history.jsonl", "file-history/notes/a", "debug/sub/a",
	} {
		add(t, d, rel, "x", now, 100*day)
	}
	rules := config.Default().Cleanup
	rules.MissingProjects = true
	plan, err := Plan(d, rules, now)
	if err != nil || len(plan) != 0 {
		t.Fatalf("got %+v, %v", plan, err)
	}
}

func TestScanTotalCoversWhatStays(t *testing.T) {
	d, now := newDir(t), time.Now()
	add(t, d, transcript(1), talk, now, 20*day)
	add(t, d, transcript(2), talk, now, day/2)
	plan, total, err := Scan(d, config.Default().Cleanup, now)
	if err != nil || len(plan) != 1 || plan[0].Size == 0 || total != 2*plan[0].Size {
		t.Fatalf("got %d candidates, total %d, %v", len(plan), total, err)
	}
}
