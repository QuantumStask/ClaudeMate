// Package config stores the user's ClaudeMate settings.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

const (
	currentVersion = 1
	// MaxDays is the largest age a rule accepts.
	MaxDays = 3650
)

// Config is the content of config.json.
type Config struct {
	Version    int        `json:"version"`
	Cleanup    Cleanup    `json:"cleanup"`
	Schedule   Schedule   `json:"schedule"`
	Statusline Statusline `json:"statusline"`
}

// Cleanup selects which data is moved to the trash.
type Cleanup struct {
	OldSessions     bool `json:"old_sessions"`
	OldDays         int  `json:"old_days"`
	EmptySessions   bool `json:"empty_sessions"`
	MissingProjects bool `json:"missing_projects"`
	AuxFiles        bool `json:"aux_files"`
	TrashDays       int  `json:"trash_days"`
}

// TrashAge is how long cleaned data can be restored.
func (c Cleanup) TrashAge() time.Duration { return time.Duration(c.TrashDays) * 24 * time.Hour }

// Schedule says when the cleanup runs. Weekday 0 is Sunday and only matters
// when Weekly is set.
type Schedule struct {
	Enabled bool `json:"enabled"`
	Weekly  bool `json:"weekly"`
	Weekday int  `json:"weekday"`
	Hour    int  `json:"hour"`
	Minute  int  `json:"minute"`
}

// Statusline describes the status line. Components are shown in slice order.
type Statusline struct {
	Preset    string `json:"preset"`
	Separator string `json:"separator"`
	Icons     bool   `json:"icons"`
	// NerdFont picks icons that need a patched font in the terminal.
	NerdFont   bool        `json:"nerd_font,omitempty"`
	Components []Component `json:"components"`
}

// Component is one part of the status line.
type Component struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Line    int    `json:"line"`
	Color   string `json:"color"`
	// Bar draws a percentage as a bar. It only matters when HasBar is true.
	Bar bool `json:"bar,omitempty"`
}

// Home returns the ClaudeMate data directory: CLAUDEMATE_HOME or ~/.claudemate.
func Home() (string, error) {
	if home := os.Getenv("CLAUDEMATE_HOME"); home != "" {
		return filepath.Abs(home)
	}
	return DefaultHome()
}

// DefaultHome returns ~/.claudemate.
func DefaultHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claudemate"), nil
}

// Path returns the location of config.json inside home.
func Path(home string) string { return filepath.Join(home, "config.json") }

// Default returns the settings used before the user saves any.
func Default() Config {
	components, _ := Preset(PresetDeveloper)
	return Config{
		Version: currentVersion,
		Cleanup: Cleanup{
			OldSessions:   true,
			OldDays:       14,
			EmptySessions: true,
			AuxFiles:      true,
			TrashDays:     7,
		},
		Schedule:   Schedule{Hour: 12},
		Statusline: Statusline{Preset: PresetDeveloper, Separator: " │ ", Icons: true, Components: components},
	}
}

// Load reads config.json. A missing file gives Default; a broken or invalid one
// gives an error, because guessing cleanup rules could remove the wrong data.
func Load(home string) (Config, error) {
	data, err := os.ReadFile(Path(home))
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	c := Default()
	// Decoding into the default slice would merge old elements into new ones.
	c.Statusline.Components = nil
	// A file from before icons existed keeps its look.
	c.Statusline.Icons = false
	// A misspelt key would silently leave a rule at its default.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", Path(home), err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Config{}, fmt.Errorf("%s: unexpected data after the settings", Path(home))
	}
	if c.Statusline.Components == nil {
		c.Statusline.Components, _ = Preset(c.Statusline.Preset)
	}
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", Path(home), err)
	}
	return c, nil
}

// Save validates c and writes it to config.json.
func Save(home string, c Config) error {
	c.Version = currentVersion
	if err := c.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return fsutil.WriteAtomic(Path(home), append(data, '\n'), 0o600)
}

func (c Config) validate() error {
	inRange := func(name string, v, low, high int) error {
		if v < low || v > high {
			return fmt.Errorf("%s must be between %d and %d, got %d", name, low, high, v)
		}
		return nil
	}
	errs := []error{
		inRange("version", c.Version, 1, currentVersion),
		inRange("cleanup.old_days", c.Cleanup.OldDays, 1, MaxDays),
		inRange("cleanup.trash_days", c.Cleanup.TrashDays, 1, MaxDays),
		inRange("schedule.weekday", c.Schedule.Weekday, 0, 6),
		inRange("schedule.hour", c.Schedule.Hour, 0, 23),
		inRange("schedule.minute", c.Schedule.Minute, 0, 59),
	}
	if name := c.Statusline.Preset; name != PresetCustom && !slices.Contains(PresetNames, name) {
		errs = append(errs, fmt.Errorf("statusline.preset: unknown preset %q", name))
	}
	seen := map[string]bool{}
	for i, comp := range c.Statusline.Components {
		name := fmt.Sprintf("statusline.components[%d]", i)
		if !slices.Contains(ComponentIDs, comp.ID) {
			errs = append(errs, fmt.Errorf("%s.id: unknown component %q", name, comp.ID))
		}
		if seen[comp.ID] {
			errs = append(errs, fmt.Errorf("%s.id: duplicate component %q", name, comp.ID))
		}
		seen[comp.ID] = true
		if !slices.Contains(Colors, comp.Color) {
			errs = append(errs, fmt.Errorf("%s.color: unknown color %q", name, comp.Color))
		}
		errs = append(errs, inRange(name+".line", comp.Line, 1, 2))
	}
	return errors.Join(errs...)
}
