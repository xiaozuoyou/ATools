package recent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const fileName = "recent_tools.json"

type persisted struct {
	Version int      `json:"version"`
	IDs     []string `json:"ids"`
}

// Store persists most-recently-used feature IDs in MRU order.
type Store struct {
	mu  sync.RWMutex
	dir string
	ids []string
}

// Open loads recent tool order from dir (starting empty if the file does not exist).
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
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
	seen := make(map[string]struct{}, len(data.IDs))
	for _, id := range data.IDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		s.ids = append(s.ids, id)
	}
	return s, nil
}

// Order returns a snapshot of recently used feature IDs, most recent first.
func (s *Store) Order() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.ids)
}

// Record promotes id to the front of the recent list and persists it atomically.
func (s *Store) Record(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.ids) > 0 && s.ids[0] == id {
		return nil
	}
	if idx := slices.Index(s.ids, id); idx >= 0 {
		s.ids = slices.Delete(s.ids, idx, idx+1)
	}
	s.ids = append([]string{id}, s.ids...)
	return s.saveLocked()
}

func (s *Store) path() string {
	return filepath.Join(s.dir, fileName)
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(persisted{Version: 1, IDs: s.ids}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(s.path(), data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".recent-*.tmp")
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
