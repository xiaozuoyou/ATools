package history

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxItems = 200
	historyFileName = "history.json"
	imagesDirName   = "images"
)

// Kind identifies the clipboard item type.
type Kind string

const (
	KindText  Kind = "text"
	KindImage Kind = "image"
	KindFiles Kind = "files"
)

// Item represents one persisted clipboard history entry.
type Item struct {
	ID        string    `json:"id"`
	Kind      Kind      `json:"kind"`
	Text      string    `json:"text,omitempty"`
	ImageFile string    `json:"image_file,omitempty"`
	Files     []string  `json:"files,omitempty"`
	Width     int       `json:"width,omitempty"`
	Height    int       `json:"height,omitempty"`
	Hash      string    `json:"hash"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Equal reports whether two items represent the same persisted state.
func (i Item) Equal(other Item) bool {
	return i.ID == other.ID &&
		i.Kind == other.Kind &&
		i.Text == other.Text &&
		i.ImageFile == other.ImageFile &&
		slices.Equal(i.Files, other.Files) &&
		i.Width == other.Width &&
		i.Height == other.Height &&
		i.Hash == other.Hash &&
		i.CreatedAt.Equal(other.CreatedAt) &&
		i.UpdatedAt.Equal(other.UpdatedAt)
}

type persistedData struct {
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}

// Store manages clipboard history persistence, deduplication, and retention limits.
type Store struct {
	mu       sync.RWMutex
	dir      string
	maxItems int
	items    []Item
	seq      uint64
	now      func() time.Time
}

// HashBytes returns the lowercase hex SHA-256 digest of b.
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// CleanFilePaths trims, cleans, and deduplicates file paths while preserving order.
func CleanFilePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// HashFiles computes a stable, order-independent digest for a batch of file paths.
func HashFiles(paths []string) string {
	cleaned := CleanFilePaths(paths)
	if len(cleaned) == 0 {
		return ""
	}
	sorted := slices.Clone(cleaned)
	slices.Sort(sorted)
	return HashBytes([]byte(strings.Join(sorted, "\x00")))
}

// Open loads clipboard history from dir, creating the directory structure if needed.
func Open(dir string, maxItems int) (*Store, error) {
	if maxItems <= 0 {
		maxItems = DefaultMaxItems
	}
	if err := os.MkdirAll(filepath.Join(dir, imagesDirName), 0o755); err != nil {
		return nil, err
	}

	s := &Store{
		dir:      dir,
		maxItems: maxItems,
		now:      time.Now,
	}

	raw, err := os.ReadFile(s.historyPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}

	var data persistedData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", historyFileName, err)
	}

	cleaned := make([]Item, 0, len(data.Items))
	dirty := false
	for _, it := range data.Items {
		switch it.Kind {
		case KindText:
			if strings.TrimSpace(it.Text) == "" {
				dirty = true
				continue
			}
			if it.Hash == "" {
				it.Hash = HashBytes([]byte(it.Text))
				dirty = true
			}
		case KindImage:
			if it.ImageFile == "" {
				dirty = true
				continue
			}
			if _, err := os.Stat(s.imagePath(it.ImageFile)); err != nil {
				dirty = true
				continue
			}
		case KindFiles:
			cleanedFiles := CleanFilePaths(it.Files)
			if len(cleanedFiles) == 0 {
				dirty = true
				continue
			}
			if !slices.Equal(it.Files, cleanedFiles) {
				it.Files = cleanedFiles
				dirty = true
			}
			if it.Hash == "" {
				it.Hash = HashFiles(cleanedFiles)
				dirty = true
			}
		default:
			dirty = true
			continue
		}
		if it.ID == "" {
			it.ID = s.nextID(it.CreatedAt)
			dirty = true
		}
		cleaned = append(cleaned, it)
	}

	s.items = cleaned
	if evicted := s.trimLocked(); len(evicted) > 0 {
		s.removeUnusedImagesLocked(evicted)
		dirty = true
	}
	if dirty {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Dir returns the store's root data directory.
func (s *Store) Dir() string {
	return s.dir
}

// Items returns a copy of all items ordered from newest to oldest.
func (s *Store) Items() []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.items)
}

// AddText inserts or promotes a plain-text entry to the top of the history.
// Empty or whitespace-only text is ignored and returns added=false.
func (s *Store) AddText(text string) (Item, bool, error) {
	if strings.TrimSpace(text) == "" {
		return Item{}, false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	hash := HashBytes([]byte(text))

	var entry Item
	if idx := slices.IndexFunc(s.items, func(it Item) bool {
		return it.Kind == KindText && it.Text == text
	}); idx >= 0 {
		entry = s.items[idx]
		entry.Hash = hash
		entry.UpdatedAt = now
		s.items = slices.Delete(s.items, idx, idx+1)
	} else {
		entry = Item{
			ID:        s.nextID(now),
			Kind:      KindText,
			Text:      text,
			Hash:      hash,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}

	s.items = append([]Item{entry}, s.items...)
	evicted := s.trimLocked()
	if err := s.saveLocked(); err != nil {
		return Item{}, false, err
	}
	s.removeUnusedImagesLocked(evicted)
	return entry, true, nil
}

// AddImage validates PNG bytes, stores them under images/, and inserts or promotes the entry.
func (s *Store) AddImage(pngData []byte) (Item, bool, error) {
	if len(pngData) == 0 {
		return Item{}, false, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		return Item{}, false, fmt.Errorf("invalid png image: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	hash := HashBytes(pngData)
	relPath := imagesDirName + "/" + hash + ".png"
	absPath := s.imagePath(relPath)

	if _, err := os.Stat(absPath); errors.Is(err, os.ErrNotExist) {
		if err := writeFileAtomic(absPath, pngData, 0o644); err != nil {
			return Item{}, false, err
		}
	}

	var entry Item
	if idx := slices.IndexFunc(s.items, func(it Item) bool {
		return it.Kind == KindImage && it.Hash == hash
	}); idx >= 0 {
		entry = s.items[idx]
		entry.ImageFile = relPath
		entry.Width = cfg.Width
		entry.Height = cfg.Height
		entry.UpdatedAt = now
		s.items = slices.Delete(s.items, idx, idx+1)
	} else {
		entry = Item{
			ID:        s.nextID(now),
			Kind:      KindImage,
			ImageFile: relPath,
			Width:     cfg.Width,
			Height:    cfg.Height,
			Hash:      hash,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}

	s.items = append([]Item{entry}, s.items...)
	evicted := s.trimLocked()
	if err := s.saveLocked(); err != nil {
		return Item{}, false, err
	}
	s.removeUnusedImagesLocked(evicted)
	return entry, true, nil
}

// AddFiles inserts or promotes a file-list clipboard entry (e.g. copied from Finder).
// Empty path slices are ignored and return added=false.
func (s *Store) AddFiles(paths []string) (Item, bool, error) {
	cleaned := CleanFilePaths(paths)
	if len(cleaned) == 0 {
		return Item{}, false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	hash := HashFiles(cleaned)

	var entry Item
	if idx := slices.IndexFunc(s.items, func(it Item) bool {
		return it.Kind == KindFiles && it.Hash == hash
	}); idx >= 0 {
		entry = s.items[idx]
		entry.Files = cleaned
		entry.Hash = hash
		entry.UpdatedAt = now
		s.items = slices.Delete(s.items, idx, idx+1)
	} else {
		entry = Item{
			ID:        s.nextID(now),
			Kind:      KindFiles,
			Files:     cleaned,
			Hash:      hash,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}

	s.items = append([]Item{entry}, s.items...)
	evicted := s.trimLocked()
	if err := s.saveLocked(); err != nil {
		return Item{}, false, err
	}
	s.removeUnusedImagesLocked(evicted)
	return entry, true, nil
}

// ImagePath returns the absolute path on disk for an image item.
func (s *Store) ImagePath(item Item) string {
	if item.ImageFile == "" {
		return ""
	}
	return s.imagePath(item.ImageFile)
}

// ReadImage reads the persisted PNG bytes for an image item.
func (s *Store) ReadImage(item Item) ([]byte, error) {
	if item.Kind != KindImage || item.ImageFile == "" {
		return nil, errors.New("history: item is not an image")
	}
	return os.ReadFile(s.imagePath(item.ImageFile))
}

// Clear removes all history records and their image files.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	evicted := s.items
	s.items = nil
	if err := s.saveLocked(); err != nil {
		return err
	}
	s.removeUnusedImagesLocked(evicted)
	return nil
}

// Filter returns items matching all whitespace-separated keywords in query (case-insensitive).
func Filter(items []Item, query string) []Item {
	return FilterByKind(items, "", query)
}

// FilterByKind filters items by optional Kind (empty means all kinds) and whitespace-separated query tokens.
func FilterByKind(items []Item, kind Kind, query string) []Item {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if kind == "" && len(tokens) == 0 {
		return slices.Clone(items)
	}

	out := make([]Item, 0, len(items))
	for _, it := range items {
		if kind != "" && it.Kind != kind {
			continue
		}
		if len(tokens) > 0 {
			haystack := searchableText(it)
			matched := true
			for _, tok := range tokens {
				if !strings.Contains(haystack, tok) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func searchableText(it Item) string {
	switch it.Kind {
	case KindImage:
		return strings.ToLower(fmt.Sprintf("图片 image png %dx%d %d×%d", it.Width, it.Height, it.Width, it.Height))
	case KindFiles:
		var b strings.Builder
		b.WriteString("文件 file files ")
		for _, p := range it.Files {
			b.WriteString(filepath.Base(p))
			b.WriteByte(' ')
			b.WriteString(p)
			b.WriteByte(' ')
		}
		return strings.ToLower(b.String())
	default:
		return strings.ToLower(it.Text)
	}
}

func (s *Store) historyPath() string {
	return filepath.Join(s.dir, historyFileName)
}

func (s *Store) imagePath(rel string) string {
	return filepath.Join(s.dir, filepath.FromSlash(rel))
}

func (s *Store) nextID(t time.Time) string {
	s.seq++
	return strconv.FormatInt(t.UnixNano(), 36) + "-" + strconv.FormatUint(s.seq, 36)
}

func (s *Store) trimLocked() []Item {
	if len(s.items) <= s.maxItems {
		return nil
	}
	evicted := slices.Clone(s.items[s.maxItems:])
	s.items = slices.Clone(s.items[:s.maxItems])
	return evicted
}

func (s *Store) removeUnusedImagesLocked(evicted []Item) {
	if len(evicted) == 0 {
		return
	}
	inUse := make(map[string]struct{}, len(s.items))
	for _, it := range s.items {
		if it.Kind == KindImage && it.ImageFile != "" {
			inUse[it.ImageFile] = struct{}{}
		}
	}
	for _, it := range evicted {
		if it.Kind != KindImage || it.ImageFile == "" {
			continue
		}
		if _, ok := inUse[it.ImageFile]; ok {
			continue
		}
		_ = os.Remove(s.imagePath(it.ImageFile))
	}
}

func (s *Store) saveLocked() error {
	payload := persistedData{
		Version: 1,
		Items:   s.items,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(s.historyPath(), data, 0o644)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".atools-*.tmp")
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
	if err := tmp.Chmod(perm); err != nil {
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
