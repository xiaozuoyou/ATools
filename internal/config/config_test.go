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
	if cfg.TriggerMode != DefaultTriggerMode {
		t.Fatalf("TriggerMode = %q, want %q", cfg.TriggerMode, DefaultTriggerMode)
	}
	if cfg.DoubleCtrlMs != DefaultDoubleCtrlMs {
		t.Fatalf("DoubleCtrlMs = %d, want %d", cfg.DoubleCtrlMs, DefaultDoubleCtrlMs)
	}
	if cfg.MaxItems != DefaultMaxItems {
		t.Fatalf("MaxItems = %d, want %d", cfg.MaxItems, DefaultMaxItems)
	}
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("expected config.json to be created: %v", err)
	}
}

func TestLoadPreservesCustomValuesAndNormalizesLegacyOrInvalidFields(t *testing.T) {
	dir := t.TempDir()
	raw := `{"shortcut":"Alt+Space","double_ctrl_ms":260,"max_items":0}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.TriggerMode != DefaultTriggerMode {
		t.Fatalf("TriggerMode = %q, want %q", cfg.TriggerMode, DefaultTriggerMode)
	}
	if cfg.DoubleCtrlMs != 260 {
		t.Fatalf("DoubleCtrlMs = %d, want 260", cfg.DoubleCtrlMs)
	}
	if cfg.MaxItems != DefaultMaxItems {
		t.Fatalf("MaxItems = %d, want %d", cfg.MaxItems, DefaultMaxItems)
	}
}

func TestLoadClampsDoubleCtrlMs(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Config{DoubleCtrlMs: 50, MaxItems: 100}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DoubleCtrlMs != MinDoubleCtrlMs {
		t.Fatalf("DoubleCtrlMs = %d, want %d", cfg.DoubleCtrlMs, MinDoubleCtrlMs)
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
	if cfg != Default() {
		t.Fatalf("unexpected fallback cfg: %+v", cfg)
	}
}
