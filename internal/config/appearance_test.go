package config

import (
	"os"
	"testing"
)

func TestAppearanceConfigPersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()

	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Appearance != DefaultAppearance {
		t.Fatalf("default Appearance = %q, want %q", cfg.Appearance, DefaultAppearance)
	}

	cfg.Appearance = AppearanceDark
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Appearance != AppearanceDark {
		t.Fatalf("reloaded Appearance = %q, want %q", reloaded.Appearance, AppearanceDark)
	}

	// Missing, unsupported and padded values: padded ones normalize, the rest fall back.
	for raw, want := range map[string]string{
		`{}`:                      AppearanceAuto,
		`{"appearance":"sepia"}`:  AppearanceAuto,
		`{"appearance":""}`:       AppearanceAuto,
		`{"appearance":" DARK "}`: AppearanceDark,
		`{"appearance":"Light"}`:  AppearanceLight,
	} {
		if err := os.WriteFile(Path(dir), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got.Appearance != want {
			t.Fatalf("Load(%s) Appearance = %q, want %q", raw, got.Appearance, want)
		}
	}

	for mode, want := range map[string]bool{
		"auto": true, "light": true, " dark ": true,
		"sepia": false, "": false,
	} {
		if ValidAppearance(mode) != want {
			t.Fatalf("ValidAppearance(%q) = %v, want %v", mode, !want, want)
		}
	}
}
