package statusline

import (
	"reflect"
	"strings"
	"testing"
)

const fullInput = `{
  "model": {"id": "claude-opus", "display_name": "Opus"},
  "cwd": "/elsewhere",
  "workspace": {"current_dir": "/projects/ClaudeMate"},
  "context_window": {"used_percentage": 42},
  "cost": {"total_cost_usd": 1.25, "total_lines_added": 12, "total_lines_removed": 3},
  "pr": {"number": 7},
  "rate_limits": {"five_hour": {"used_percentage": 62, "resets_at": 1800007800}, "seven_day": {"used_percentage": 18, "resets_at": 1800360000}}
}`

func TestParseFull(t *testing.T) {
	want := Sample()
	want.Branch = nil
	if got := Parse(strings.NewReader(fullInput)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParsePartial(t *testing.T) {
	for _, data := range []string{
		``, `{}`, `null`, `[]`, `{"model":`, "\x00\xff",
		`{"model":null,"workspace":null,"context_window":{"used_percentage":null},"rate_limits":{"five_hour":null}}`,
	} {
		if got := Parse(strings.NewReader(data)); got != (Input{}) {
			t.Errorf("%q: got %+v, want nothing", data, got)
		}
	}
}

func TestParseWrongType(t *testing.T) {
	got := Parse(strings.NewReader(`{"model":5,"cwd":"/a","cost":{"total_cost_usd":2,"total_lines_added":"x"}}`))
	if got.Model != nil || got.LinesAdded != nil {
		t.Errorf("wrong types were used: %+v", got)
	}
	if got.CostUSD == nil || *got.CostUSD != 2 || got.Dir == nil || *got.Dir != "/a" {
		t.Errorf("good fields were lost: %+v", got)
	}
}
