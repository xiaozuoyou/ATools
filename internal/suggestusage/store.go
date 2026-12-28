package suggestusage

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const fileName = "suggestion_usage.json"

type persisted struct {
	Version int            `json:"version"`
	Counts  map[string]int `json:"counts"`
}

// Store persists execution counts for contextual suggestions, keyed by stable
// identifiers (FeatureID for plugins, action ID for system quick actions).
type Store struct {
	mu     sync.RWMutex
	dir    string
	counts map[string]int
}

// Open loads suggestion usage counts from dir (starting empty if the file does not exist).
// If the file contains invalid JSON, an empty store is returned alongside the parse error
// so callers can log and continue safely.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:    dir,
		counts: map[string]int{},
	}
	raw, err := os.ReadFile(s.path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}

	var data persisted
	if err := json.Unmarshal(raw, &data); err != nil {
		return s, err
	}
	for rawKey, n := range data.Counts {
		key := strings.TrimSpace(rawKey)
		if key == "" || n <= 0 {
			continue
		}
		s.counts[key] += n
	}
	return s, nil
}

// Count returns the recorded execution count for key (0 if never recorded).
func (s *Store) Count(key string) int {
	if s == nil {
		return 0
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.counts[key]
}

// Counts returns a copy of all recorded execution counts.
func (s *Store) Counts() map[string]int {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.counts)
}

// Record increments the execution count for key and persists the updated map atomically.
func (s *Store) Record(key string) error {
	if s == nil {
		return nil
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[key]++
	return s.saveLocked()
}

func (s *Store) path() string {
	return filepath.Join(s.dir, fileName)
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(persisted{Version: 1, Counts: s.counts}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(s.path(), data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".suggestion_usage-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}
