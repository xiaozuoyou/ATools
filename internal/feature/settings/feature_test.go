package settingsfeature

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
)

func TestSettingsViewTriggerProxyLoginAndVersion(t *testing.T) {
	state := State{
		TriggerMode: config.TriggerDoubleCtrl,
		ProxyMode:   config.ProxyModeSystem,
		OpenAtLogin: false,
		Version:     "v26.1227.1",
	}

	var failNextTrigger error
	var failNextLogin error

	f := New(Options{
		GetState: func() State { return state },
		ApplyTrigger: func(mode, shortcut string) error {
			if failNextTrigger != nil {
				err := failNextTrigger
				failNextTrigger = nil
				return err
			}
			state.TriggerMode = mode
			state.TriggerShortcut = shortcut
			return nil
		},
		ApplyProxy: func(mode, addr string) (string, error) {
			state.ProxyMode = mode
			state.ProxyAddr = addr
			return addr, nil
		},
		SetOpenAtLogin: func(enabled bool) error {
			if failNextLogin != nil {
				err := failNextLogin
				failNextLogin = nil
				return err
			}
			state.OpenAtLogin = enabled
			return nil
		},
	})

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{})
	}, 680, 420)

	// Displays version from single source and initial active trigger.
	if !tt.HasText("v26.1227.1") || !tt.HasText("当前：双击 Ctrl") {
		t.Fatalf("missing version or trigger badge: %q", tt.Texts())
	}

	// 1) Switch double-tap modifier to Option -> applies immediately.
	if err := tt.Click("Option"); err != nil {
		t.Fatalf("click Option: %v", err)
	}
	tt.Frame()
	if state.TriggerMode != config.TriggerDoubleOption || !tt.HasText("当前：双击 Option") {
		t.Fatalf("double Option failed: state=%+v texts=%q", state, tt.Texts())
	}

	// 2) Switch to 组合快捷键 and pick preset Option+Space.
	if err := tt.Click("组合快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("预设 Option+Space"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.TriggerMode != config.TriggerShortcut || state.TriggerShortcut != "Alt+Space" || !tt.HasText("当前：⌥Space") {
		t.Fatalf("preset Alt+Space failed: state=%+v texts=%q", state, tt.Texts())
	}

	// Conflict failure reports error and preserves previous active shortcut.
	failNextTrigger = errors.New("快捷键已被其他应用占用")
	if err := tt.Click("预设 Ctrl+Shift+Space"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("快捷键已被其他应用占用") || state.TriggerShortcut != "Alt+Space" || !tt.HasText("当前：⌥Space") {
		t.Fatalf("expected conflict error and rollback: state=%+v texts=%q", state, tt.Texts())
	}

	// Restore default returns to 双击 Ctrl.
	if err := tt.Click("恢复默认快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.TriggerMode != config.TriggerDoubleCtrl || !tt.HasText("当前：双击 Ctrl") {
		t.Fatalf("restore default failed: state=%+v texts=%q", state, tt.Texts())
	}

	// 3) Proxy configuration: invalid manual address shows error; valid host:port normalizes and saves.
	if err := tt.Click("手动代理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("代理地址"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bad-proxy")
	tt.Frame()
	if err := tt.Click("保存代理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("缺少端口号") {
		t.Fatalf("expected validation error for bad proxy: %q", tt.Texts())
	}

	// Replace with valid host:port.
	if err := tt.Focus("代理地址"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("127.0.0.1:7890")
	tt.Frame()
	if err := tt.Click("保存代理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.ProxyMode != config.ProxyModeManual || state.ProxyAddr != "http://127.0.0.1:7890" || !tt.HasText("已启用手动代理：http://127.0.0.1:7890") {
		t.Fatalf("manual proxy save failed: state=%+v texts=%q", state, tt.Texts())
	}

	// Switch to 不使用 (direct).
	if err := tt.Click("不使用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.ProxyMode != config.ProxyModeDirect {
		t.Fatalf("expected direct proxy mode, got %q", state.ProxyMode)
	}

	// 4) Open at login toggle: success and failure rollback.
	if err := tt.Click("开机启动开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !state.OpenAtLogin || !tt.HasText("已开启登录时自动启动") {
		t.Fatalf("open at login enable failed: state=%+v texts=%q", state, tt.Texts())
	}

	failNextLogin = errors.New("系统拒绝修改登录项")
	if err := tt.Click("开机启动开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !state.OpenAtLogin || !tt.HasText("系统拒绝修改登录项") || !tt.Checked("开机启动开关") {
		t.Fatalf("expected open-at-login rollback on failure: state=%+v checked=%v texts=%q", state, tt.Checked("开机启动开关"), tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestUpdateControls(t *testing.T) {
	var writes, checks int
	var refresh func()
	status := "上次检查：12-27 09:00"
	settings := New(Options{Updates: &UpdateControls{
		Automatic: func() bool { return true },
		SetAutomatic: func(enabled bool) {
			if enabled {
				t.Error("unexpected enable")
			}
			writes++
		},
		Check:    func() { checks++ },
		Status:   func() string { return status },
		OnChange: func(fn func()) func() { refresh = fn; return func() { refresh = nil } },
	}})
	tt := ui.NewTester(func() { settings.RenderView(feature.ViewHost{}) }, 680, 600)
	if writes != 0 || !tt.Checked("自动检查更新开关") || !tt.HasText(status) {
		t.Fatalf("initial writes=%d texts=%q", writes, tt.Texts())
	}
	if err := tt.Click("自动检查更新开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	status = "发现新版本 v26.1227.10"
	refresh()
	tt.Frame()
	if writes != 1 || checks != 1 || !tt.HasText(status) || tt.Checked("自动检查更新开关") {
		t.Fatalf("writes=%d checks=%d texts=%q", writes, checks, tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}
