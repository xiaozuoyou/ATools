package settingsfeature

import (
	"errors"
	"strings"

	"atools/internal/config"
	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	FeatureID = "settings"
)

// State represents the live settings snapshot shown when the Settings view opens.
type State struct {
	TriggerMode     string
	TriggerShortcut string
	ProxyMode       string
	ProxyAddr       string
	OpenAtLogin     bool
	Appearance      string
	Version         string
}

type UpdateControls struct {
	Automatic    func() bool
	SetAutomatic func(bool)
	Check        func()
	Status       func() string
	OnChange     func(func()) func()
}

// Options wires Settings UI actions into the host app (or test doubles).
type Options struct {
	Updates              *UpdateControls
	GetState             func() State
	ApplyTrigger         func(mode, shortcut string) error
	SetRecordingShortcut func(recording bool)
	ApplyProxy           func(mode, addr string) (normalizedAddr string, err error)
	SetOpenAtLogin       func(enabled bool) error
	ApplyAppearance      func(mode string) error
}

// Feature provides the built-in Settings page pinned on the home launcher.
type Feature struct {
	opts Options
}

var _ feature.CustomViewFeature = (*Feature)(nil)

// New creates the built-in Settings feature.
func New(opts Options) *Feature {
	return &Feature{opts: opts}
}

// Meta describes the always-available Settings entry (excluded from Plugin Market toggles).
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:            FeatureID,
		Name:          "设置",
		Description:   "唤醒快捷键、外观、网络代理、开机启动与版本信息",
		Version:       version.Current,
		Keywords:      []string{"设置", "偏好", "快捷键", "唤醒", "外观", "浅色", "深色", "配色", "主题", "代理", "开机启动", "版本", "更新", "update", "settings", "preferences", "config", "hotkey", "proxy", "appearance", "theme", "dark", "light", "sz"},
		Placeholder:   "设置与偏好",
		IconPNG:       icons.PNG("settings"),
		BuiltInSystem: true,
	}
}

// Match returns nil; Registry handles keyword matching for BuiltInSystem features.
func (f *Feature) Match(string) []feature.Result { return nil }

// MatchScoped returns nil because Settings renders a dedicated CustomViewFeature panel.
func (f *Feature) MatchScoped(string) []feature.Result { return nil }

func (f *Feature) currentState() State {
	var st State
	if f.opts.GetState != nil {
		st = f.opts.GetState()
	}
	if strings.TrimSpace(st.TriggerMode) == "" {
		st.TriggerMode = config.DefaultTriggerMode
	}
	if strings.TrimSpace(st.ProxyMode) == "" {
		st.ProxyMode = config.DefaultProxyMode
	}
	if !config.ValidAppearance(st.Appearance) {
		st.Appearance = config.DefaultAppearance
	}
	if strings.TrimSpace(st.Version) == "" {
		st.Version = version.Current
	}
	return st
}

func (f *Feature) applyTrigger(mode, shortcut string) error {
	if f.opts.ApplyTrigger == nil {
		return nil
	}
	return f.opts.ApplyTrigger(mode, shortcut)
}

func (f *Feature) applyProxy(mode, addr string) (string, error) {
	if mode == config.ProxyModeManual {
		_, normalized, err := config.ParseProxyURL(addr)
		if err != nil {
			return "", err
		}
		addr = normalized
	}
	if f.opts.ApplyProxy == nil {
		return addr, nil
	}
	return f.opts.ApplyProxy(mode, addr)
}

func (f *Feature) setOpenAtLogin(enabled bool) error {
	if f.opts.SetOpenAtLogin == nil {
		return errors.New("当前环境不支持开机启动设置")
	}
	return f.opts.SetOpenAtLogin(enabled)
}

func (f *Feature) applyAppearance(mode string) error {
	if f.opts.ApplyAppearance == nil {
		return nil
	}
	return f.opts.ApplyAppearance(mode)
}
