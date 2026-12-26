package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefaultConfig(t *testing.T) {
	dir := t.TempDir()

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Shortcut != DefaultShortcut {
		t.Fatalf("Shortcut = %q, want %q", cfg.Shortcut, DefaultShortcut)
	}
	if cfg.MaxItems != DefaultMaxItems {
		t.Fatalf("MaxItems = %d, want %d", cfg.MaxItems, DefaultMaxItems)
	}
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("expected config.json to be created: %v", err)
	}
}

func TestLoadPreservesCustomValuesAndNormalizesMissingFields(t *testing.T) {
	dir := t.TempDir()
	raw := `{"shortcut":"CmdOrCtrl+Shift+V","max_items":0}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Shortcut != "CmdOrCtrl+Shift+V" {
		t.Fatalf("Shortcut = %q, want CmdOrCtrl+Shift+V", cfg.Shortcut)
	}
	if cfg.MaxItems != DefaultMaxItems {
		t.Fatalf("MaxItems = %d, want %d", cfg.MaxItems, DefaultMaxItems)
	}
}

func TestLoadInvalidJSONReturnsErrorWithDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(Path(dir), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if cfg.Shortcut != DefaultShortcut || cfg.MaxItems != DefaultMaxItems {
		t.Fatalf("unexpected fallback cfg: %+v", cfg)
	}
}
