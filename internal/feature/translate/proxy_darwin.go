//go:build darwin

package translatefeature

import (
	"context"
	"os/exec"
	"time"
)

const scutilTimeout = 1500 * time.Millisecond

func readSystemProxy() SystemProxyConfig {
	ctx, cancel := context.WithTimeout(context.Background(), scutilTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "scutil", "--proxy").Output()
	if err != nil {
		return SystemProxyConfig{}
	}
	return ParseScutilProxy(string(out))
}
