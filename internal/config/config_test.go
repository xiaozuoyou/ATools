package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadCreatesDefaultConfigWithDefaultPlugins(t *testing.T) {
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
	if got := cfg.EnabledList(); !slices.Equal(got, DefaultEnabledPlugins) {
		t.Fatalf("EnabledList = %v, want %v", got, DefaultEnabledPlugins)
	}
	if cfg.TranslateProvider != DefaultTranslateProvider {
		t.Fatalf("TranslateProvider = %q, want %q", cfg.TranslateProvider, DefaultTranslateProvider)
	}
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("expected config.json to be created: %v", err)
	}
}

func TestLoadPreservesCustomValuesAndEmptyEnabledPlugins(t *testing.T) {
	dir := t.TempDir()

	// Legacy config without enabled_plugins falls back to defaults.
	raw := `{"shortcut":"Alt+Space","double_ctrl_ms":260,"max_items":0}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy failed: %v", err)
	}
	if cfg.DoubleCtrlMs != 260 || cfg.MaxItems != DefaultMaxItems || !slices.Equal(cfg.EnabledList(), DefaultEnabledPlugins) || cfg.TranslateProvider != DefaultTranslateProvider {
		t.Fatalf("unexpected legacy normalized cfg: %+v", cfg)
	}

	// Saving custom translate provider persists across reload.
	cfg.TranslateProvider = "Youdao"
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save translate provider: %v", err)
	}
	reloadedProvider, err := Load(dir)
	if err != nil {
		t.Fatalf("reload translate provider: %v", err)
	}
	if reloadedProvider.TranslateProvider != "youdao" {
		t.Fatalf("TranslateProvider = %q, want youdao", reloadedProvider.TranslateProvider)
	}

	// Explicitly saving an empty list must persist as empty across restart.
	cfg.SetEnabledList([]string{})
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save empty plugins: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("reload empty plugins: %v", err)
	}
	if got := reloaded.EnabledList(); len(got) != 0 {
		t.Fatalf("expected empty enabled list after reload, got %v", got)
	}

	// Saving custom enabled plugins deduplicates and persists across restart.
	reloaded.SetEnabledList([]string{"clipboard", "timestamp", "clipboard"})
	if err := Save(dir, reloaded); err != nil {
		t.Fatalf("Save custom plugins: %v", err)
	}
	reloaded2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded2.EnabledList(); !slices.Equal(got, []string{"clipboard", "timestamp"}) {
		t.Fatalf("EnabledList = %v, want [clipboard timestamp]", got)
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
	if cfg.TriggerMode != DefaultTriggerMode || !slices.Equal(cfg.EnabledList(), DefaultEnabledPlugins) {
		t.Fatalf("unexpected fallback cfg: %+v", cfg)
	}
}
