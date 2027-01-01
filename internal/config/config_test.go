package config

import (
	"bytes"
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
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("expected config.json to be created: %v", err)
	}
}

func TestLoadPreservesCustomValuesAndEmptyEnabledPlugins(t *testing.T) {
	dir := t.TempDir()

	// Legacy config without enabled_plugins falls back to defaults.
	raw := `{"shortcut":"Alt+Space","double_ctrl_ms":260,"max_items":0,"translate_provider":"legacy"}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy failed: %v", err)
	}
	if cfg.DoubleCtrlMs != 260 || cfg.MaxItems != DefaultMaxItems || !slices.Equal(cfg.EnabledList(), DefaultEnabledPlugins) {
		t.Fatalf("unexpected legacy normalized cfg: %+v", cfg)
	}

	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(saved, []byte("translate_provider")) {
		t.Fatal("obsolete translation setting persisted")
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

func TestTriggerAndProxyConfigPersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()

	// Valid manual proxy formats normalize cleanly.
	u1, norm1, err := ParseProxyURL("127.0.0.1:7890")
	if err != nil || u1 == nil || norm1 != "http://127.0.0.1:7890" {
		t.Fatalf("ParseProxyURL host:port = (%v, %q, %v)", u1, norm1, err)
	}
	u2, norm2, err := ParseProxyURL("socks5://127.0.0.1:7891")
	if err != nil || u2 == nil || norm2 != "socks5://127.0.0.1:7891" {
		t.Fatalf("ParseProxyURL socks5 = (%v, %q, %v)", u2, norm2, err)
	}
	for _, bad := range []string{"", "127.0.0.1", "ftp://127.0.0.1:21", "127.0.0.1:99999", ":7890"} {
		if _, _, err := ParseProxyURL(bad); err == nil {
			t.Fatalf("expected error for invalid proxy %q", bad)
		}
	}

	// Save shortcut trigger and manual proxy, verify persistence across Load.
	cfg := Default()
	cfg.TriggerMode = TriggerShortcut
	cfg.TriggerShortcut = "Alt+Space"
	cfg.ProxyMode = ProxyModeManual
	cfg.ProxyAddr = "127.0.0.1:7890"
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.TriggerMode != TriggerShortcut || reloaded.TriggerShortcut != "Alt+Space" {
		t.Fatalf("reloaded trigger = (%q, %q)", reloaded.TriggerMode, reloaded.TriggerShortcut)
	}
	if reloaded.ProxyMode != ProxyModeManual || reloaded.ProxyAddr != "http://127.0.0.1:7890" {
		t.Fatalf("reloaded proxy = (%q, %q)", reloaded.ProxyMode, reloaded.ProxyAddr)
	}
	if got := TriggerDisplayLabel(reloaded.TriggerMode, reloaded.TriggerShortcut); got != "⌥Space" {
		t.Fatalf("TriggerDisplayLabel = %q, want ⌥Space", got)
	}
	if got := TriggerDisplayLabel(TriggerDoubleOption, ""); got != "双击 Option" {
		t.Fatalf("TriggerDisplayLabel double_option = %q", got)
	}
}

func TestClipboardContextMaxAge(t *testing.T) {
	if got := Default().ClipboardContextMaxAgeSeconds; got != 60 {
		t.Errorf("default age = %d, want 60", got)
	}
	for raw, want := range map[string]int{
		`{}`: 60,
		`{"clipboard_context_max_age_seconds":-1}`:  60,
		`{"clipboard_context_max_age_seconds":0}`:   60,
		`{"clipboard_context_max_age_seconds":600}`: 60,
		`{"clipboard_context_max_age_seconds":45}`:  45,
		`{"clipboard_context_max_age_seconds":120}`: 120,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(Path(dir), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(dir)
		if err != nil || cfg.ClipboardContextMaxAgeSeconds != want {
			t.Errorf("%s: age = %d, want %d, err = %v", raw, cfg.ClipboardContextMaxAgeSeconds, want, err)
		}
	}
}
