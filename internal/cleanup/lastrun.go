package cleanup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

// LastRun summarises the latest cleanup, so the interface can report on runs
// nobody watched.
type LastRun struct {
	At    time.Time `json:"at"`
	Count int       `json:"count"`
	Bytes int64     `json:"bytes"`
	Error string    `json:"error,omitempty"`
}

func lastRunPath(home string) string { return filepath.Join(home, "last-run.json") }

// ReadLastRun returns false when there is no readable record.
func ReadLastRun(home string) (LastRun, bool) {
	var r LastRun
	data, err := os.ReadFile(lastRunPath(home))
	if err != nil || json.Unmarshal(data, &r) != nil {
		return LastRun{}, false
	}
	return r, true
}

func writeLastRun(home string, r LastRun) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(lastRunPath(home), append(data, '\n'), 0o600)
}
