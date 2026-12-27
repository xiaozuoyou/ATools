package settingsfeature

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
)

func TestSettingsAppearanceSwitchAndRollback(t *testing.T) {
	state := State{
		TriggerMode: config.TriggerDoubleCtrl,
		ProxyMode:   config.ProxyModeSystem,
		Appearance:  config.AppearanceAuto,
		Version:     "v26.1227.1",
	}

	var failNext error
	f := New(Options{
		GetState: func() State { return state },
		ApplyAppearance: func(mode string) error {
			if failNext != nil {
				err := failNext
				failNext = nil
				return err
			}
			state.Appearance = mode
			return nil
		},
	})

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{})
	}, 680, 420)

	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click 深色: %v", err)
	}
	tt.Frame()
	if state.Appearance != config.AppearanceDark || !tt.HasText("已切换为深色") {
		t.Fatalf("dark switch failed: state=%+v texts=%q", state, tt.Texts())
	}

	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色: %v", err)
	}
	tt.Frame()
	if state.Appearance != config.AppearanceLight || !tt.HasText("已切换为浅色") {
		t.Fatalf("light switch failed: state=%+v texts=%q", state, tt.Texts())
	}

	// A failed apply reports the error and keeps the previous appearance selected.
	failNext = errors.New("写入配置失败")
	if err := tt.Click("自动"); err != nil {
		t.Fatalf("click 自动: %v", err)
	}
	tt.Frame()
	if state.Appearance != config.AppearanceLight || !tt.HasText("切换外观失败：写入配置失败") {
		t.Fatalf("expected rollback to light: state=%+v texts=%q", state, tt.Texts())
	}

	// Retrying after the failure applies the switch.
	if err := tt.Click("自动"); err != nil {
		t.Fatalf("click 自动 again: %v", err)
	}
	tt.Frame()
	if state.Appearance != config.AppearanceAuto || !tt.HasText("已切换为自动") {
		t.Fatalf("auto switch failed: state=%+v texts=%q", state, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
