//go:build darwin

package translatefeature

import (
	"context"
	"os/exec"
	"time"
)

const scutilTimeout = 1500 * time.Millisecond

var execScutil = func(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "scutil", "--proxy").Output()
}

func readSystemProxy() SystemProxyConfig {
	return readSystemProxyWith(scutilTimeout, execScutil)
}

func readSystemProxyWith(timeout time.Duration, run func(context.Context) ([]byte, error)) SystemProxyConfig {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := run(ctx)
	if err != nil {
		return SystemProxyConfig{}
	}
	return ParseScutilProxy(string(out))
}
