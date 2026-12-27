package appview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
)

// canvasIsDark reports whether the panel's canvas is drawn dark at a few
// empty spots of the body area.
func canvasIsDark(tt *ui.Tester) bool {
	img := tt.Image()
	for _, p := range [][2]int{{4, 300}, {340, 300}, {670, 300}} {
		r, g, b, _ := img.At(p[0], p[1]).RGBA()
		if r>>8 > 128 || g>>8 > 128 || b>>8 > 128 {
			return false
		}
	}
	return true
}

func TestPanelAppearanceFollowsConfigAndSwitchesLive(t *testing.T) {
	panel := NewPanel(Options{
		Registry:          feature.NewRegistry(),
		InitialAppearance: config.AppearanceAuto,
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	tt.Frame()
	if canvasIsDark(tt) {
		t.Fatal("auto appearance should follow the tester's light appearance")
	}

	panel.SetAppearance(config.AppearanceDark)
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("dark appearance should force the dark theme")
	}

	panel.SetAppearance(config.AppearanceLight)
	tt.Frame()
	if canvasIsDark(tt) {
		t.Fatal("light appearance should force the light theme")
	}

	panel.SetAppearance(config.AppearanceAuto)
	tt.Frame()
	if canvasIsDark(tt) {
		t.Fatal("auto should return to the tester's light appearance")
	}

	tt.SetDark(true)
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("auto should follow the tester's dark appearance")
	}

	// Unsupported values fall back to following the system.
	panel.SetAppearance("sepia")
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("unknown appearance should fall back to auto")
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) != 0 {
		t.Errorf("static effects: %v", st)
	}
}
