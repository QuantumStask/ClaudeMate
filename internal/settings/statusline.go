// Package settings edits the statusLine entry of Claude Code's settings.json
// and leaves the rest of the file alone.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/tidwall/sjson"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

const key = "statusLine"

// ErrNotApplied means the current status line does not come from ClaudeMate.
var ErrNotApplied = errors.New("the current status line was not set by ClaudeMate")

// record remembers what ClaudeMate replaced in one settings file. Applied lists
// every command it wrote there, so an update interrupted halfway cannot make an
// own command look like the user's original.
type record struct {
	Existed  bool     `json:"existed"`
	Previous string   `json:"previous,omitempty"` // the exact JSON text
	Applied  []string `json:"applied"`
}

// ApplyStatusline makes command the status line and remembers the old value.
func ApplyStatusline(settingsPath, home, command string) error {
	data, top, err := readSettings(settingsPath)
	if err != nil {
		return err
	}
	records, err := readRecords(home)
	if err != nil {
		return err
	}
	previous, existed := top[key]
	r, known := records[settingsPath]
	if !known || !slices.Contains(r.Applied, commandOf(previous)) {
		r = record{Existed: existed, Previous: string(previous)}
		if commandOf(previous) == command {
			r = record{} // set by ClaudeMate, but its record was lost
		}
	}
	if !slices.Contains(r.Applied, command) {
		r.Applied = append(r.Applied, command)
	}
	records[settingsPath] = r

	value, err := encodeStatusline(command)
	if err != nil {
		return err
	}
	updated, err := replace(data, top, value)
	if err != nil {
		return err
	}
	// The record comes first: without it the old value could not come back.
	if err := writeRecords(home, records); err != nil {
		return err
	}
	return fsutil.WriteAtomic(settingsPath, updated, 0o600)
}

// RemoveStatusline puts back what was there before ApplyStatusline. It returns
// ErrNotApplied when somebody changed the status line since.
func RemoveStatusline(settingsPath, home string) error {
	data, top, err := readSettings(settingsPath)
	if err != nil {
		return err
	}
	records, err := readRecords(home)
	if err != nil {
		return err
	}
	r, known := records[settingsPath]
	if !known || !slices.Contains(r.Applied, commandOf(top[key])) {
		return ErrNotApplied
	}
	var previous []byte
	if r.Existed {
		previous = []byte(r.Previous)
	}
	updated, err := replace(data, top, previous)
	if err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(settingsPath, updated, 0o600); err != nil {
		return err
	}
	delete(records, settingsPath)
	return writeRecords(home, records)
}

// StatuslineApplied reports whether ClaudeMate's status line is in use.
func StatuslineApplied(settingsPath, home string) (bool, error) {
	_, top, err := readSettings(settingsPath)
	if err != nil {
		return false, err
	}
	records, err := readRecords(home)
	if err != nil {
		return false, err
	}
	return slices.Contains(records[settingsPath].Applied, commandOf(top[key])), nil
}

func readSettings(path string) (data []byte, top map[string]json.RawMessage, err error) {
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = []byte("{}\n"), nil
	}
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if top == nil {
		return nil, nil, fmt.Errorf("%s: not a JSON object", path)
	}
	return data, top, nil
}

func commandOf(statusline json.RawMessage) string {
	var v struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(statusline, &v) != nil {
		return ""
	}
	return v.Command
}

func encodeStatusline(command string) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // keep & readable
	enc.SetIndent("  ", "  ")
	err := enc.Encode(struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Padding int    `json:"padding"`
	}{"command", command, 0})
	return bytes.TrimSpace(b.Bytes()), err
}

// replace sets the statusLine value, or removes it when value is nil, and
// verifies that nothing else in the document changed.
func replace(data []byte, top map[string]json.RawMessage, value []byte) ([]byte, error) {
	var updated []byte
	var err error
	_, exists := top[key]
	switch {
	case value == nil:
		updated, err = sjson.DeleteBytes(data, key)
	case exists:
		updated, err = sjson.SetRawBytes(data, key, value)
	default:
		updated = appendKey(data, value)
	}
	if err != nil {
		return nil, err
	}

	want := maps.Clone(top)
	delete(want, key)
	if value != nil {
		want[key] = value
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(updated, &got); err != nil {
		return nil, fmt.Errorf("edit %s: %w", key, err)
	}
	if !maps.EqualFunc(got, want, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		return nil, fmt.Errorf("cannot edit %s without changing other settings", key)
	}
	return updated, nil
}

// appendKey adds statusLine as the last key of a JSON object that lacks it.
func appendKey(data, value []byte) []byte {
	end := bytes.LastIndexByte(data, '}')
	body := bytes.TrimRight(data[:end], " \t\r\n")
	var b bytes.Buffer
	b.Write(body)
	if body[len(body)-1] != '{' {
		b.WriteByte(',')
	}
	b.WriteString("\n  \"" + key + "\": ")
	b.Write(value)
	b.WriteByte('\n')
	b.Write(data[end:])
	return b.Bytes()
}

func recordsPath(home string) string { return filepath.Join(home, "statusline-backup.json") }

func readRecords(home string) (map[string]record, error) {
	records := map[string]record{}
	data, err := os.ReadFile(recordsPath(home))
	if errors.Is(err, fs.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("%s: %w", recordsPath(home), err)
	}
	if records == nil {
		return nil, fmt.Errorf("%s: not a JSON object", recordsPath(home))
	}
	return records, nil
}

func writeRecords(home string, records map[string]record) error {
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return fsutil.WriteAtomic(recordsPath(home), append(data, '\n'), 0o600)
}
