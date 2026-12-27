package settingsfeature

import (
	"errors"
	"strings"

	"atools/internal/config"
	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "settings"
	accentColor = "#64748B"
)

var gearIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`,
)

// State represents the live settings snapshot shown when the Settings view opens.
type State struct {
	TriggerMode     string
	TriggerShortcut string
	ProxyMode       string
	ProxyAddr       string
	OpenAtLogin     bool
	Version         string
}

// Options wires Settings UI actions into the host app (or test doubles).
type Options struct {
	GetState             func() State
	ApplyTrigger         func(mode, shortcut string) error
	SetRecordingShortcut func(recording bool)
	ApplyProxy           func(mode, addr string) (normalizedAddr string, err error)
	SetOpenAtLogin       func(enabled bool) error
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
		Description:   "唤醒快捷键、网络代理、开机启动与版本信息",
		Version:       version.Current,
		Keywords:      []string{"设置", "偏好", "快捷键", "唤醒", "代理", "开机启动", "版本", "settings", "preferences", "config", "hotkey", "proxy", "sz"},
		Placeholder:   "设置与偏好",
		IconSVG:       gearIconSVG,
		Color:         accentColor,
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
