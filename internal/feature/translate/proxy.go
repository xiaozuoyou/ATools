package translatefeature

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"atools/internal/config"
)

const systemProxyCacheTTL = 3 * time.Second

// ProxySettings holds user-configured proxy preferences read dynamically on every request.
type ProxySettings struct {
	Mode string // config.ProxyModeSystem, config.ProxyModeManual, config.ProxyModeDirect
	Addr string // e.g. "127.0.0.1:7890" or "socks5://127.0.0.1:7891"
}

// SystemProxyConfig holds proxy settings parsed from macOS `scutil --proxy`.
type SystemProxyConfig struct {
	HTTPEnable  bool
	HTTPProxy   string
	HTTPPort    int
	HTTPSEnable bool
	HTTPSProxy  string
	HTTPSPort   int
	SOCKSEnable bool
	SOCKSProxy  string
	SOCKSPort   int
	Exceptions  []string
}

// ParseScutilProxy parses the text output of `scutil --proxy`.
func ParseScutilProxy(output string) SystemProxyConfig {
	var cfg SystemProxyConfig
	inExceptions := false

	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if inExceptions {
			if strings.HasPrefix(line, "}") {
				inExceptions = false
				continue
			}
			if _, val, ok := splitKV(line); ok && val != "" {
				cfg.Exceptions = append(cfg.Exceptions, val)
			}
			continue
		}

		key, val, ok := splitKV(line)
		if !ok {
			continue
		}
		if key == "ExceptionsList" && strings.Contains(val, "<array>") {
			inExceptions = true
			continue
		}
		switch key {
		case "HTTPEnable":
			cfg.HTTPEnable = val == "1"
		case "HTTPProxy":
			cfg.HTTPProxy = val
		case "HTTPPort":
			if p, err := strconv.Atoi(val); err == nil && p > 0 {
				cfg.HTTPPort = p
			}
		case "HTTPSEnable":
			cfg.HTTPSEnable = val == "1"
		case "HTTPSProxy":
			cfg.HTTPSProxy = val
		case "HTTPSPort":
			if p, err := strconv.Atoi(val); err == nil && p > 0 {
				cfg.HTTPSPort = p
			}
		case "SOCKSEnable":
			cfg.SOCKSEnable = val == "1"
		case "SOCKSProxy":
			cfg.SOCKSProxy = val
		case "SOCKSPort":
			if p, err := strconv.Atoi(val); err == nil && p > 0 {
				cfg.SOCKSPort = p
			}
		}
	}
	return cfg
}

// ProxyURLFor picks the appropriate proxy URL for reqURL according to macOS system proxy settings.
// For HTTPS requests, HTTP/HTTPS proxy entries use the "http" proxy scheme so Go's http.Transport
// establishes a standard HTTP CONNECT tunnel to the proxy (matching macOS Secure Web Proxy behavior).
func (cfg SystemProxyConfig) ProxyURLFor(reqURL *url.URL) (*url.URL, error) {
	if reqURL == nil {
		return nil, nil
	}
	if cfg.isBypassed(reqURL.Hostname()) {
		return nil, nil
	}

	scheme := strings.ToLower(reqURL.Scheme)
	switch scheme {
	case "https":
		if cfg.HTTPSEnable && cfg.HTTPSProxy != "" {
			return buildProxyURL("http", cfg.HTTPSProxy, cfg.HTTPSPort)
		}
		if cfg.HTTPEnable && cfg.HTTPProxy != "" {
			return buildProxyURL("http", cfg.HTTPProxy, cfg.HTTPPort)
		}
		if cfg.SOCKSEnable && cfg.SOCKSProxy != "" {
			return buildProxyURL("socks5", cfg.SOCKSProxy, cfg.SOCKSPort)
		}
	case "http":
		if cfg.HTTPEnable && cfg.HTTPProxy != "" {
			return buildProxyURL("http", cfg.HTTPProxy, cfg.HTTPPort)
		}
		if cfg.SOCKSEnable && cfg.SOCKSProxy != "" {
			return buildProxyURL("socks5", cfg.SOCKSProxy, cfg.SOCKSPort)
		}
	default:
		if cfg.SOCKSEnable && cfg.SOCKSProxy != "" {
			return buildProxyURL("socks5", cfg.SOCKSProxy, cfg.SOCKSPort)
		}
	}
	return nil, nil
}

func (cfg SystemProxyConfig) isBypassed(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	ip := net.ParseIP(h)
	for _, rawRule := range cfg.Exceptions {
		rule := strings.ToLower(strings.TrimSpace(rawRule))
		if rule == "" {
			continue
		}
		if rule == h {
			return true
		}
		if strings.HasPrefix(rule, "*.") {
			suffix := rule[1:] // ".local"
			if strings.HasSuffix(h, suffix) || h == rule[2:] {
				return true
			}
			continue
		}
		if strings.HasPrefix(rule, ".") && strings.HasSuffix(h, rule) {
			return true
		}
		if ip != nil && strings.Contains(rule, "/") {
			if matchCIDROrShortPrefix(ip, rule) {
				return true
			}
		}
	}
	return false
}

func matchCIDROrShortPrefix(ip net.IP, rule string) bool {
	if _, ipNet, err := net.ParseCIDR(rule); err == nil {
		return ipNet.Contains(ip)
	}
	// Handle macOS shorthand prefixes such as "169.254/16" or "10/8".
	parts := strings.SplitN(rule, "/", 2)
	if len(parts) != 2 {
		return false
	}
	octets := strings.Split(parts[0], ".")
	if len(octets) >= 1 && len(octets) < 4 {
		for len(octets) < 4 {
			octets = append(octets, "0")
		}
		expanded := strings.Join(octets, ".") + "/" + parts[1]
		if _, ipNet, err := net.ParseCIDR(expanded); err == nil {
			return ipNet.Contains(ip)
		}
	}
	return false
}

func buildProxyURL(defaultScheme, host string, port int) (*url.URL, error) {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return nil, nil
	}
	// Preserve an explicit scheme if the user entered one (e.g. "https://proxy.corp:443").
	if strings.Contains(trimmed, "://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return nil, err
		}
		if port > 0 && u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(port))
		}
		return u, nil
	}
	authority := trimmed
	if port > 0 {
		authority = net.JoinHostPort(trimmed, strconv.Itoa(port))
	} else if strings.Contains(trimmed, ":") && !strings.HasPrefix(trimmed, "[") {
		// Bare IPv6 literal without port
		authority = "[" + trimmed + "]"
	}
	return url.Parse(defaultScheme + "://" + authority)
}

func splitKV(line string) (key, val string, ok bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	val = strings.TrimSpace(line[idx+1:])
	return key, val, key != ""
}

// NewCombinedProxyFunc prefers envProxy (e.g. http.ProxyFromEnvironment) and falls back
// to systemProxy when no environment proxy applies.
func NewCombinedProxyFunc(
	envProxy func(*http.Request) (*url.URL, error),
	systemProxy func() SystemProxyConfig,
) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		if envProxy != nil {
			u, err := envProxy(req)
			if err != nil || u != nil {
				return u, err
			}
		}
		if systemProxy == nil || req == nil {
			return nil, nil
		}
		return systemProxy().ProxyURLFor(req.URL)
	}
}

func newCachedSystemProxy(ttl time.Duration, now func() time.Time, load func() SystemProxyConfig) func() SystemProxyConfig {
	if now == nil {
		now = time.Now
	}
	var (
		mu      sync.Mutex
		cached  SystemProxyConfig
		expires time.Time
	)
	return func() SystemProxyConfig {
		mu.Lock()
		defer mu.Unlock()
		t := now()
		if !expires.IsZero() && t.Before(expires) {
			return cached
		}
		cached = load()
		expires = t.Add(ttl)
		return cached
	}
}

// NewUserAwareProxyFunc selects proxy in strict priority order:
//  1. User settings == "direct": direct connection (nil)
//  2. User settings == "manual": parsed manual proxy URL (http/https/socks5)
//  3. Otherwise ("system"): envProxy (http.ProxyFromEnvironment), falling back to systemProxy.
func NewUserAwareProxyFunc(
	getUserSettings func() ProxySettings,
	envProxy func(*http.Request) (*url.URL, error),
	systemProxy func() SystemProxyConfig,
) func(*http.Request) (*url.URL, error) {
	fallback := NewCombinedProxyFunc(envProxy, systemProxy)
	return func(req *http.Request) (*url.URL, error) {
		if getUserSettings != nil {
			ps := getUserSettings()
			switch strings.ToLower(strings.TrimSpace(ps.Mode)) {
			case config.ProxyModeDirect:
				return nil, nil
			case config.ProxyModeManual:
				u, _, err := config.ParseProxyURL(ps.Addr)
				if err != nil {
					return nil, err
				}
				return u, nil
			}
		}
		return fallback(req)
	}
}

func defaultProxyFunc() func(*http.Request) (*url.URL, error) {
	return proxyFuncWithUser(nil)
}

func proxyFuncWithUser(getUserSettings func() ProxySettings) func(*http.Request) (*url.URL, error) {
	return NewUserAwareProxyFunc(
		getUserSettings,
		http.ProxyFromEnvironment,
		newCachedSystemProxy(systemProxyCacheTTL, time.Now, readSystemProxy),
	)
}
