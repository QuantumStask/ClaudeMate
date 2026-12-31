package statusline

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// gitBranch returns the branch checked out in dir, a short commit id for a
// detached HEAD, or "". It reads HEAD directly, since starting git for every
// update of the line would be slow.
func gitBranch(dir string) string {
	if !filepath.IsAbs(dir) {
		return ""
	}
	for {
		if gitDir, ok := findGitDir(dir); ok {
			return readHead(filepath.Join(gitDir, "HEAD"))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func findGitDir(dir string) (string, bool) {
	path := filepath.Join(dir, ".git")
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		return path, true
	}
	// In a worktree or submodule .git is a file that names the real directory.
	// A damaged file still ends the search: the parent is another repository.
	target := strings.TrimSpace(strings.TrimPrefix(readSmall(path), "gitdir: "))
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return target, true
}

func readHead(path string) string {
	head := strings.TrimSpace(readSmall(path))
	if ref, ok := strings.CutPrefix(head, "ref: "); ok {
		branch := strings.TrimPrefix(ref, "refs/heads/")
		if branch == ".invalid" {
			return "" // the reftable format keeps the branch elsewhere
		}
		return branch
	}
	if len(head) < 40 || strings.Trim(head, "0123456789abcdef") != "" {
		return ""
	}
	return head[:7]
}

func readSmall(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "" // opening a pipe would block
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return ""
	}
	return string(data)
}
