package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	TriggerDoubleCtrl   = "double_ctrl"
	TriggerDoubleOption = "double_option"
	TriggerDoubleShift  = "double_shift"
	TriggerDoubleCmd    = "double_cmd"
	TriggerShortcut     = "shortcut"

	DefaultTriggerMode                   = TriggerDoubleCtrl
	DefaultDoubleCtrlMs                  = 300
	MinDoubleCtrlMs                      = 120
	MaxDoubleCtrlMs                      = 1000
	DefaultMaxItems                      = 200
	DefaultClipboardContextMaxAgeSeconds = 60

	ProxyModeSystem  = "system"
	ProxyModeManual  = "manual"
	ProxyModeDirect  = "direct"
	DefaultProxyMode = ProxyModeSystem

	AppearanceAuto    = "auto"
	AppearanceLight   = "light"
	AppearanceDark    = "dark"
	DefaultAppearance = AppearanceAuto

	fileName = "config.json"
)

// DefaultEnabledPlugins lists built-in plugins enabled on first launch: every
// official plugin ships enabled and users remove the ones they do not need in
// the Plugin Market. Keep in sync with the plugins main.go registers.
var DefaultEnabledPlugins = []string{
	"clipboard",
	"timestamp",
	"calculator",
	"urlencode",
	"base64",
	"jsonformat",
	"random",
	"launcher",
	"filesearch",
	"imgcompress",
	"imgconvert",
	"crop",
	"imgresize",
	"removebg",
	"qrcode",
	"translate",
}

// Config holds persisted user settings for ATools.
type Config struct {
	TriggerMode                   string    `json:"trigger_mode"`
	TriggerShortcut               string    `json:"trigger_shortcut,omitempty"`
	DoubleCtrlMs                  int       `json:"double_ctrl_ms"`
	ClipboardContextMaxAgeSeconds int       `json:"clipboard_context_max_age_seconds,omitempty"`
	MaxItems                      int       `json:"max_items"`
	EnabledPlugins                *[]string `json:"enabled_plugins,omitempty"`
	ProxyMode                     string    `json:"proxy_mode,omitempty"`
	ProxyAddr                     string    `json:"proxy_addr,omitempty"`
	Appearance                    string    `json:"appearance,omitempty"`
}

// Default returns the default ATools configuration.
func Default() Config {
	enabled := slices.Clone(DefaultEnabledPlugins)
	return Config{
		TriggerMode:                   DefaultTriggerMode,
		DoubleCtrlMs:                  DefaultDoubleCtrlMs,
		MaxItems:                      DefaultMaxItems,
		ClipboardContextMaxAgeSeconds: DefaultClipboardContextMaxAgeSeconds,
		EnabledPlugins:                &enabled,
		ProxyMode:                     DefaultProxyMode,
		Appearance:                    DefaultAppearance,
	}
}

// ValidAppearance reports whether mode is a supported appearance mode.
func ValidAppearance(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case AppearanceAuto, AppearanceLight, AppearanceDark:
		return true
	default:
		return false
	}
}

// IsDoubleTapTrigger reports whether mode uses double-tapping a modifier key.
func IsDoubleTapTrigger(mode string) bool {
	switch mode {
	case TriggerDoubleCtrl, TriggerDoubleOption, TriggerDoubleShift, TriggerDoubleCmd:
		return true
	default:
		return false
	}
}

// TriggerDisplayLabel returns a concise human-readable label for the configured wake trigger.
func TriggerDisplayLabel(mode, shortcut string) string {
	switch mode {
	case TriggerDoubleOption:
		return "双击 Option"
	case TriggerDoubleShift:
		return "双击 Shift"
	case TriggerDoubleCmd:
		return "双击 Cmd"
	case TriggerShortcut:
		if trimmed := strings.TrimSpace(shortcut); trimmed != "" {
			return formatAcceleratorLabel(trimmed)
		}
		return "双击 Ctrl"
	default:
		return "双击 Ctrl"
	}
}

func formatAcceleratorLabel(acc string) string {
	return strings.NewReplacer(
		"CmdOrCtrl+", "⌘",
		"Super+", "⌘",
		"Cmd+", "⌘",
		"Command+", "⌘",
		"Ctrl+", "⌃",
		"Control+", "⌃",
		"Alt+", "⌥",
		"Option+", "⌥",
		"Shift+", "⇧",
	).Replace(acc)
}

// ParseProxyURL validates and normalizes a manual proxy address.
// Accepts "host:port" (defaults to http://) or full http/https/socks5/socks5h URLs.
func ParseProxyURL(raw string) (*url.URL, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", errors.New("请输入代理地址（如 127.0.0.1:7890 或 socks5://127.0.0.1:7891）")
	}
	candidate := trimmed
	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil {
		return nil, "", fmt.Errorf("代理地址格式无效：%v", err)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, "", fmt.Errorf("不支持的代理协议 %q（仅支持 http / https / socks5）", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, "", errors.New("代理地址缺少主机名")
	}
	portStr := u.Port()
	if portStr == "" {
		return nil, "", errors.New("代理地址缺少端口号（例如 127.0.0.1:7890）")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, "", fmt.Errorf("代理端口无效：%q（需在 1~65535 之间）", portStr)
	}
	u.Scheme = scheme
	u.Host = net.JoinHostPort(host, strconv.Itoa(port))
	return u, u.String(), nil
}

// EnabledList returns a copy of the enabled plugin IDs.
func (c Config) EnabledList() []string {
	if c.EnabledPlugins == nil {
		return slices.Clone(DefaultEnabledPlugins)
	}
	return slices.Clone(*c.EnabledPlugins)
}

// SetEnabledList replaces the enabled plugin IDs with a deduplicated copy.
func (c *Config) SetEnabledList(ids []string) {
	cleaned := dedupeIDs(ids)
	c.EnabledPlugins = &cleaned
}

// Path returns the path to config.json inside dir.
func Path(dir string) string {
	return filepath.Join(dir, fileName)
}

// Load reads config.json from dir, creating it with defaults if it does not exist.
func Load(dir string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(Path(dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := Save(dir, cfg); saveErr != nil {
				return cfg, saveErr
			}
			return cfg, nil
		}
		return cfg, err
	}

	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		return cfg, err
	}
	return normalize(parsed), nil
}

// Save writes cfg atomically to config.json inside dir.
func Save(dir string, cfg Config) error {
	cfg = normalize(cfg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(Path(dir), data, 0o644)
}

func normalize(cfg Config) Config {
	cfg.TriggerMode = strings.ToLower(strings.TrimSpace(cfg.TriggerMode))
	cfg.TriggerShortcut = strings.TrimSpace(cfg.TriggerShortcut)
	switch cfg.TriggerMode {
	case TriggerDoubleCtrl, TriggerDoubleOption, TriggerDoubleShift, TriggerDoubleCmd:
	case TriggerShortcut:
		if cfg.TriggerShortcut == "" {
			cfg.TriggerMode = DefaultTriggerMode
		}
	default:
		cfg.TriggerMode = DefaultTriggerMode
	}

	if cfg.DoubleCtrlMs <= 0 {
		cfg.DoubleCtrlMs = DefaultDoubleCtrlMs
	} else if cfg.DoubleCtrlMs < MinDoubleCtrlMs {
		cfg.DoubleCtrlMs = MinDoubleCtrlMs
	} else if cfg.DoubleCtrlMs > MaxDoubleCtrlMs {
		cfg.DoubleCtrlMs = MaxDoubleCtrlMs
	}
	// 旧版会将默认值 600 秒写入配置，归一化时一并迁移到新默认值。
	if age := cfg.ClipboardContextMaxAgeSeconds; age == 600 || age <= 0 || int64(age) > math.MaxInt64/int64(time.Second) {
		cfg.ClipboardContextMaxAgeSeconds = DefaultClipboardContextMaxAgeSeconds
	}
	if cfg.MaxItems <= 0 {
		cfg.MaxItems = DefaultMaxItems
	}
	if cfg.EnabledPlugins == nil {
		def := slices.Clone(DefaultEnabledPlugins)
		cfg.EnabledPlugins = &def
	} else {
		cleaned := dedupeIDs(*cfg.EnabledPlugins)
		cfg.EnabledPlugins = &cleaned
	}
	cfg.ProxyMode = strings.ToLower(strings.TrimSpace(cfg.ProxyMode))
	cfg.ProxyAddr = strings.TrimSpace(cfg.ProxyAddr)
	switch cfg.ProxyMode {
	case ProxyModeSystem, ProxyModeDirect:
	case ProxyModeManual:
		if _, normalized, err := ParseProxyURL(cfg.ProxyAddr); err == nil {
			cfg.ProxyAddr = normalized
		} else {
			cfg.ProxyMode = DefaultProxyMode
		}
	default:
		cfg.ProxyMode = DefaultProxyMode
	}
	cfg.Appearance = strings.ToLower(strings.TrimSpace(cfg.Appearance))
	switch cfg.Appearance {
	case AppearanceAuto, AppearanceLight, AppearanceDark:
	default:
		cfg.Appearance = DefaultAppearance
	}
	return cfg
}

func dedupeIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}
