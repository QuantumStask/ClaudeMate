// Package statusline turns the JSON Claude Code sends into a status line.
package statusline

import (
	"encoding/json"
	"io"
	"time"
)

const maxInput = 4 << 20

// Input holds the values the components use. A nil field was absent, null, or
// of an unexpected type.
type Input struct {
	Model          *string
	Dir            *string
	Branch         *string // only set by Sample; Claude Code does not send it
	ContextPercent *float64
	CostUSD        *float64
	LinesAdded     *float64
	LinesRemoved   *float64
	PR             *float64
	Limit5h        *float64
	Limit7d        *float64
	Reset5h        *float64 // Unix seconds
	Reset7d        *float64
}

// Parse reads the JSON from Claude Code. It never fails: whatever cannot be
// read is left nil, because a status line with fewer parts beats none.
func Parse(r io.Reader) Input {
	data, err := io.ReadAll(io.LimitReader(r, maxInput))
	if err != nil {
		return Input{}
	}
	in := Input{
		Model:          lookup[string](data, "model", "display_name"),
		Dir:            lookup[string](data, "workspace", "current_dir"),
		ContextPercent: lookup[float64](data, "context_window", "used_percentage"),
		CostUSD:        lookup[float64](data, "cost", "total_cost_usd"),
		LinesAdded:     lookup[float64](data, "cost", "total_lines_added"),
		LinesRemoved:   lookup[float64](data, "cost", "total_lines_removed"),
		PR:             lookup[float64](data, "pr", "number"),
		Limit5h:        lookup[float64](data, "rate_limits", "five_hour", "used_percentage"),
		Limit7d:        lookup[float64](data, "rate_limits", "seven_day", "used_percentage"),
		Reset5h:        lookup[float64](data, "rate_limits", "five_hour", "resets_at"),
		Reset7d:        lookup[float64](data, "rate_limits", "seven_day", "resets_at"),
	}
	if in.Dir == nil {
		in.Dir = lookup[string](data, "cwd")
	}
	return in
}

// lookup decodes each value on its own, so one surprising field cannot hide the
// others.
func lookup[T any](data json.RawMessage, path ...string) *T {
	for _, key := range path {
		var object map[string]json.RawMessage
		if json.Unmarshal(data, &object) != nil {
			return nil
		}
		data = object[key]
	}
	var value *T
	if json.Unmarshal(data, &value) != nil {
		return nil
	}
	return value
}

// SampleTime is the current time that goes with Sample.
var SampleTime = time.Unix(1_800_000_000, 0)

// Sample returns values for a preview.
func Sample() Input {
	return Input{
		Model:          ptr("Opus"),
		Dir:            ptr("/projects/ClaudeMate"),
		Branch:         ptr("main"),
		ContextPercent: ptr(42.0),
		CostUSD:        ptr(1.25),
		LinesAdded:     ptr(12.0),
		LinesRemoved:   ptr(3.0),
		PR:             ptr(7.0),
		Limit5h:        ptr(62.0),
		Limit7d:        ptr(18.0),
		Reset5h:        ptr(float64(SampleTime.Add(130 * time.Minute).Unix())),
		Reset7d:        ptr(float64(SampleTime.Add(100 * time.Hour).Unix())),
	}
}

func ptr[T any](v T) *T { return &v }
