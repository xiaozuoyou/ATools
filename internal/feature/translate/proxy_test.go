package translatefeature

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseScutilProxyAndSelection(t *testing.T) {
	sample := `
<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
    2 : localhost
    3 : 127.0.0.1
  }
  FTPPassive : 1
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7891
  HTTPSProxy : 127.0.0.1
  SOCKSEnable : 1
  SOCKSPort : 7892
  SOCKSProxy : 127.0.0.1
}
`
	cfg := ParseScutilProxy(sample)
	if !cfg.HTTPEnable || cfg.HTTPProxy != "127.0.0.1" || cfg.HTTPPort != 7890 {
		t.Fatalf("unexpected HTTP proxy parsed: %+v", cfg)
	}
	if !cfg.HTTPSEnable || cfg.HTTPSProxy != "127.0.0.1" || cfg.HTTPSPort != 7891 {
		t.Fatalf("unexpected HTTPS proxy parsed: %+v", cfg)
	}
	if !cfg.SOCKSEnable || cfg.SOCKSProxy != "127.0.0.1" || cfg.SOCKSPort != 7892 {
		t.Fatalf("unexpected SOCKS proxy parsed: %+v", cfg)
	}
	if len(cfg.Exceptions) != 4 {
		t.Fatalf("exceptions len = %d (%v), want 4", len(cfg.Exceptions), cfg.Exceptions)
	}

	// HTTPS target uses HTTPSProxy with http:// scheme so Go Transport uses HTTP CONNECT.
	httpsTarget, _ := url.Parse(defaultEndpoint)
	got, err := cfg.ProxyURLFor(httpsTarget)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7891" {
		t.Fatalf("https proxy = %v (err=%v), want http://127.0.0.1:7891", got, err)
	}

	// HTTP target uses HTTPProxy.
	httpTarget, _ := url.Parse("http://example.com/")
	got, err = cfg.ProxyURLFor(httpTarget)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("http proxy = %v (err=%v), want http://127.0.0.1:7890", got, err)
	}

	// Bypass exceptions (wildcard domain, shorthand CIDR, localhost).
	for _, bypassed := range []string{
		"https://printer.local/test",
		"https://169.254.10.20/api",
		"https://localhost:8080/x",
		"https://127.0.0.1:9000/x",
	} {
		u, _ := url.Parse(bypassed)
		if p, err := cfg.ProxyURLFor(u); err != nil || p != nil {
			t.Fatalf("expected bypass for %s, got %v (err=%v)", bypassed, p, err)
		}
	}
}

func TestSystemProxyFallbackOrderAndIPv6(t *testing.T) {
	httpsTarget, _ := url.Parse(defaultEndpoint)

	// Only HTTP proxy enabled -> HTTPS falls back to HTTP proxy (CONNECT).
	onlyHTTP := ParseScutilProxy(`
<dictionary> {
  HTTPEnable : 1
  HTTPProxy : 127.0.0.1
  HTTPPort : 8888
  HTTPSEnable : 0
  HTTPSProxy : 127.0.0.1
  HTTPSPort : 8889
}
`)
	got, err := onlyHTTP.ProxyURLFor(httpsTarget)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:8888" {
		t.Fatalf("fallback HTTP proxy = %v (err=%v), want http://127.0.0.1:8888", got, err)
	}

	// Only SOCKS proxy enabled -> HTTPS falls back to socks5://.
	onlySOCKS := ParseScutilProxy(`
<dictionary> {
  SOCKSEnable : 1
  SOCKSProxy : ::1
  SOCKSPort : 1080
}
`)
	got, err = onlySOCKS.ProxyURLFor(httpsTarget)
	if err != nil || got == nil || got.String() != "socks5://[::1]:1080" {
		t.Fatalf("fallback SOCKS proxy = %v (err=%v), want socks5://[::1]:1080", got, err)
	}

	// Empty / disabled dictionary -> direct connection (nil).
	empty := ParseScutilProxy("<dictionary> {\n}\n")
	if got, err := empty.ProxyURLFor(httpsTarget); err != nil || got != nil {
		t.Fatalf("empty proxy = %v (err=%v), want nil", got, err)
	}
}

func TestCombinedProxyPrefersEnvAndCachesSystemProxy(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, defaultEndpoint, nil)
	envURL, _ := url.Parse("http://env-proxy.local:8080")

	var sysCalls atomic.Int32
	nowTime := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	cachedSys := newCachedSystemProxy(3*time.Second, func() time.Time { return nowTime }, func() SystemProxyConfig {
		sysCalls.Add(1)
		return SystemProxyConfig{
			HTTPSEnable: true,
			HTTPSProxy:  "127.0.0.1",
			HTTPSPort:   7890,
		}
	})

	// 1) When envProxy returns a URL, env wins and system proxy is not queried.
	withEnv := NewCombinedProxyFunc(func(*http.Request) (*url.URL, error) {
		return envURL, nil
	}, cachedSys)
	got, err := withEnv(req)
	if err != nil || got == nil || got.String() != envURL.String() {
		t.Fatalf("withEnv = %v (err=%v), want %s", got, err, envURL)
	}
	if sysCalls.Load() != 0 {
		t.Fatalf("system proxy should not be called when env proxy is set, calls=%d", sysCalls.Load())
	}

	// 2) When envProxy returns nil, falls back to system proxy and caches within TTL.
	withoutEnv := NewCombinedProxyFunc(func(*http.Request) (*url.URL, error) {
		return nil, nil
	}, cachedSys)
	got1, err := withoutEnv(req)
	if err != nil || got1 == nil || got1.String() != "http://127.0.0.1:7890" {
		t.Fatalf("withoutEnv first = %v (err=%v)", got1, err)
	}
	got2, err := withoutEnv(req)
	if err != nil || got2 == nil || got2.String() != "http://127.0.0.1:7890" {
		t.Fatalf("withoutEnv cached = %v (err=%v)", got2, err)
	}
	if sysCalls.Load() != 1 {
		t.Fatalf("expected 1 cached system proxy read within TTL, got %d", sysCalls.Load())
	}

	// 3) After TTL expires, system proxy reloads.
	nowTime = nowTime.Add(4 * time.Second)
	if _, err := withoutEnv(req); err != nil {
		t.Fatal(err)
	}
	if sysCalls.Load() != 2 {
		t.Fatalf("expected system proxy reload after TTL, calls=%d", sysCalls.Load())
	}
}

func TestUserAwareProxyPriorityAndHotReload(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, defaultEndpoint, nil)
	envURL, _ := url.Parse("http://env-proxy.local:8080")
	sysCfg := func() SystemProxyConfig {
		return SystemProxyConfig{HTTPSEnable: true, HTTPSProxy: "127.0.0.1", HTTPSPort: 7890}
	}

	cur := ProxySettings{Mode: "manual", Addr: "socks5://127.0.0.1:10808"}
	proxyFn := NewUserAwareProxyFunc(
		func() ProxySettings { return cur },
		func(*http.Request) (*url.URL, error) { return envURL, nil },
		sysCfg,
	)

	// 1) Manual proxy overrides both env and system proxy.
	got, err := proxyFn(req)
	if err != nil || got == nil || got.String() != "socks5://127.0.0.1:10808" {
		t.Fatalf("manual proxy = %v (err=%v), want socks5://127.0.0.1:10808", got, err)
	}

	// 2) Switching to direct bypasses env and system proxy immediately.
	cur = ProxySettings{Mode: "direct"}
	got, err = proxyFn(req)
	if err != nil || got != nil {
		t.Fatalf("direct mode = %v (err=%v), want nil", got, err)
	}

	// 3) Switching back to system resumes env/system fallback immediately.
	cur = ProxySettings{Mode: "system"}
	got, err = proxyFn(req)
	if err != nil || got == nil || got.String() != envURL.String() {
		t.Fatalf("system mode = %v (err=%v), want %s", got, err, envURL)
	}

	// 4) Invalid manual proxy address surfaces parse error.
	cur = ProxySettings{Mode: "manual", Addr: "ftp://127.0.0.1:21"}
	if got, err := proxyFn(req); err == nil || got != nil {
		t.Fatalf("invalid manual proxy = (%v, %v), want error", got, err)
	}
}

func TestSystemProxyExplicitSchemeBareIPv6AndCIDRBypass(t *testing.T) {
	cfg := SystemProxyConfig{
		HTTPEnable:  true,
		HTTPProxy:   "https://proxy.corp",
		HTTPPort:    443,
		SOCKSEnable: true,
		SOCKSProxy:  "::1",
		Exceptions:  []string{".corp.internal", "10.0.0.0/8"},
	}
	u, _ := url.Parse("http://example.com/")
	got, err := cfg.ProxyURLFor(u)
	if err != nil || got == nil || got.String() != "https://proxy.corp:443" {
		t.Fatalf("explicit scheme proxy = %v (err=%v)", got, err)
	}
	for _, bypassed := range []string{"http://api.corp.internal/", "https://10.20.30.40/test"} {
		bu, _ := url.Parse(bypassed)
		if p, err := cfg.ProxyURLFor(bu); err != nil || p != nil {
			t.Fatalf("expected bypass for %s, got %v (err=%v)", bypassed, p, err)
		}
	}
	other, _ := url.Parse("ftp://files.example.com/")
	got, err = cfg.ProxyURLFor(other)
	if err != nil || got == nil || got.String() != "socks5://[::1]" {
		t.Fatalf("bare IPv6 SOCKS = %v (err=%v)", got, err)
	}
}
