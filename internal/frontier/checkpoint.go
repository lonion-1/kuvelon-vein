package frontier

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Checkpoint is a persisted snapshot of pending frontier URLs, written so a
// run can resume instead of restarting from seeds.
type Checkpoint struct {
	URLs    []string  `json:"urls"`
	SavedAt time.Time `json:"saved_at"`
}

// SaveCheckpoint atomically writes urls as JSON to path
// (write-temp-then-rename, 0600).
func SaveCheckpoint(path string, urls []string) error {
	cp := Checkpoint{URLs: urls, SavedAt: time.Now().UTC()}
	raw, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCheckpoint reads a checkpoint written by SaveCheckpoint and returns
// its URL list.
func LoadCheckpoint(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil, err
	}
	return cp.URLs, nil
}
