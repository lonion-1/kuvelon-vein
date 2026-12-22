package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// KV is a minimal persistent string map backed by a single JSON file,
// enough for run checkpoints (last slot, counters, resume markers).
// An empty path keeps it purely in memory. Writes are atomic via
// write-temp-then-rename. Safe for concurrent use.
type KV struct {
	mu   sync.Mutex
	path string
	data map[string]string
}

// OpenKV loads the JSON file at path if it exists; a missing file starts
// empty and is created on the first Put.
func OpenKV(path string) (*KV, error) {
	kv := &KV{path: path, data: make(map[string]string)}
	if path == "" {
		return kv, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return kv, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &kv.data); err != nil {
			return nil, err
		}
	}
	return kv, nil
}

// Get returns the value for key and whether it was present.
func (kv *KV) Get(key string) (string, bool) {
	kv.mu.Lock()
	defer kv.mu.Unlock()
	v, ok := kv.data[key]
	return v, ok
}

// Put sets key and persists the whole map (small by design).
func (kv *KV) Put(key, value string) error {
	kv.mu.Lock()
	defer kv.mu.Unlock()
	kv.data[key] = value
	return kv.persistLocked()
}

// Delete removes key and persists.
func (kv *KV) Delete(key string) error {
	kv.mu.Lock()
	defer kv.mu.Unlock()
	delete(kv.data, key)
	return kv.persistLocked()
}

func (kv *KV) persistLocked() error {
	if kv.path == "" {
		return nil
	}
	raw, err := json.Marshal(kv.data)
	if err != nil {
		return err
	}
	tmp := kv.path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(kv.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, kv.path)
}
