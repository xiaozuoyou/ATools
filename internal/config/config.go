package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultTriggerMode  = "double_ctrl"
	DefaultDoubleCtrlMs = 300
	MinDoubleCtrlMs     = 120
	MaxDoubleCtrlMs     = 1000
	DefaultMaxItems     = 200
	fileName            = "config.json"
)

// Config holds persisted user settings for ATools.
type Config struct {
	TriggerMode  string `json:"trigger_mode"`
	DoubleCtrlMs int    `json:"double_ctrl_ms"`
	MaxItems     int    `json:"max_items"`
}

// Default returns the default ATools configuration.
func Default() Config {
	return Config{
		TriggerMode:  DefaultTriggerMode,
		DoubleCtrlMs: DefaultDoubleCtrlMs,
		MaxItems:     DefaultMaxItems,
	}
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
	return cfg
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
