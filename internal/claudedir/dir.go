// Package claudedir locates the Claude Code data directory and decides which
// parts of it may be cleaned.
package claudedir

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// AuxDirs are directories of disposable files that belong to no session.
var AuxDirs = []string{"debug", "shell-snapshots", "paste-cache"}

var sessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsSessionID reports whether s has the form Claude Code uses for session ids.
func IsSessionID(s string) bool { return sessionID.MatchString(s) }

// Dir is a Claude Code data directory. Root is absolute and has no symlinks.
type Dir struct{ Root string }

// Resolve finds the data directory: override, then CLAUDE_CONFIG_DIR, then
// ~/.claude. The directory must exist.
func Resolve(override string) (Dir, error) {
	path := override
	if path == "" {
		path = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Dir{}, err
		}
		path = filepath.Join(home, ".claude")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Dir{}, err
	}
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Dir{}, fmt.Errorf("find Claude Code directory: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return Dir{}, err
	}
	if !info.IsDir() {
		return Dir{}, fmt.Errorf("find Claude Code directory: %s is not a directory", root)
	}
	return Dir{Root: root}, nil
}

// Settings returns the path of the user settings file.
func (d Dir) Settings() string { return filepath.Join(d.Root, "settings.json") }

// Cleanable reports whether path is one ClaudeMate may move or restore. It is
// an allowlist: anything not recognised is refused, and so is any path that
// goes through a symlink. The path itself does not need to exist, but where a
// file is expected a directory is refused, since it could hold anything.
func (d Dir) Cleanable(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	rel, err := filepath.Rel(d.Root, path)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if slices.Contains(parts, "..") {
		return false
	}
	if !allowed(parts) || d.throughSymlink(parts) {
		return false
	}
	if slices.Contains(AuxDirs, parts[0]) || strings.HasSuffix(path, ".jsonl") {
		info, err := os.Lstat(path)
		return os.IsNotExist(err) || err == nil && info.Mode().IsRegular()
	}
	return true
}

func allowed(parts []string) bool {
	switch {
	case len(parts) == 3 && parts[0] == "projects":
		return IsSessionID(strings.TrimSuffix(parts[2], ".jsonl"))
	case len(parts) == 2 && parts[0] == "file-history":
		return IsSessionID(parts[1])
	case len(parts) == 2:
		return slices.Contains(AuxDirs, parts[0])
	}
	return false
}

func (d Dir) throughSymlink(parts []string) bool {
	path := d.Root
	for _, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return false
		}
		if err != nil || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return true
		}
	}
	return false
}
