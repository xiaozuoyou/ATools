package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	DefaultTriggerMode       = "double_ctrl"
	DefaultDoubleCtrlMs      = 300
	MinDoubleCtrlMs          = 120
	MaxDoubleCtrlMs          = 1000
	DefaultMaxItems          = 200
	DefaultTranslateProvider = "google"
	fileName                 = "config.json"
)

// DefaultEnabledPlugins lists built-in plugins enabled on first launch.
var DefaultEnabledPlugins = []string{"clipboard"}

// Config holds persisted user settings for ATools.
type Config struct {
	TriggerMode       string    `json:"trigger_mode"`
	DoubleCtrlMs      int       `json:"double_ctrl_ms"`
	MaxItems          int       `json:"max_items"`
	EnabledPlugins    *[]string `json:"enabled_plugins,omitempty"`
	TranslateProvider string    `json:"translate_provider,omitempty"`
}

// Default returns the default ATools configuration.
func Default() Config {
	enabled := slices.Clone(DefaultEnabledPlugins)
	return Config{
		TriggerMode:       DefaultTriggerMode,
		DoubleCtrlMs:      DefaultDoubleCtrlMs,
		MaxItems:          DefaultMaxItems,
		EnabledPlugins:    &enabled,
		TranslateProvider: DefaultTranslateProvider,
	}
}

// EnabledList returns a copy of the enabled plugin IDs.
func (c Config) EnabledList() []string {
	if c.EnabledPlugins == nil {
		return slices.Clone(DefaultEnabledPlugins)
	}
	return slices.Clone(*c.EnabledPlugins)
}

// SetEnabledList replaces the enabled plugin IDs with a deduplicated copy.
func (c *Config) SetEnabledList(ids []string) {
	cleaned := dedupeIDs(ids)
	c.EnabledPlugins = &cleaned
}

// Path returns the path to config.json inside dir.
func Path(dir string) string {
	return filepath.Join(dir, fileName)
}

// Load reads config.json from dir, creating it with defaults if it does not exist.
func Load(dir string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(Path(dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := Save(dir, cfg); saveErr != nil {
				return cfg, saveErr
			}
			return cfg, nil
		}
		return cfg, err
	}

	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		return cfg, err
	}
	return normalize(parsed), nil
}

// Save writes cfg atomically to config.json inside dir.
func Save(dir string, cfg Config) error {
	cfg = normalize(cfg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(Path(dir), data, 0o644)
}

func normalize(cfg Config) Config {
	cfg.TriggerMode = strings.TrimSpace(cfg.TriggerMode)
	if cfg.TriggerMode == "" {
		cfg.TriggerMode = DefaultTriggerMode
	}
	if cfg.DoubleCtrlMs <= 0 {
		cfg.DoubleCtrlMs = DefaultDoubleCtrlMs
	} else if cfg.DoubleCtrlMs < MinDoubleCtrlMs {
		cfg.DoubleCtrlMs = MinDoubleCtrlMs
	} else if cfg.DoubleCtrlMs > MaxDoubleCtrlMs {
		cfg.DoubleCtrlMs = MaxDoubleCtrlMs
	}
	if cfg.MaxItems <= 0 {
		cfg.MaxItems = DefaultMaxItems
	}
	if cfg.EnabledPlugins == nil {
		def := slices.Clone(DefaultEnabledPlugins)
		cfg.EnabledPlugins = &def
	} else {
		cleaned := dedupeIDs(*cfg.EnabledPlugins)
		cfg.EnabledPlugins = &cleaned
	}
	cfg.TranslateProvider = strings.ToLower(strings.TrimSpace(cfg.TranslateProvider))
	if cfg.TranslateProvider == "" {
		cfg.TranslateProvider = DefaultTranslateProvider
	}
	return cfg
}

func dedupeIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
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
