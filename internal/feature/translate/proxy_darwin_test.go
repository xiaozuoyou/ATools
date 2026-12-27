//go:build darwin

package translatefeature

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestReadSystemProxyDarwinSmokeAndFallback(t *testing.T) {
	// Live offline smoke test against macOS scutil --proxy (must not hang or panic).
	_ = readSystemProxy()

	// Command failure falls back to empty config.
	if got := readSystemProxyWith(time.Second, func(context.Context) ([]byte, error) {
		return nil, errors.New("scutil failed")
	}); got.HTTPEnable || got.HTTPSEnable || got.SOCKSEnable {
		t.Fatalf("expected empty config on error, got %+v", got)
	}

	// Timeout cancels context and falls back to empty config.
	canceled := make(chan struct{}, 1)
	got := readSystemProxyWith(15*time.Millisecond, func(ctx context.Context) ([]byte, error) {
		<-ctx.Done()
		canceled <- struct{}{}
		return nil, ctx.Err()
	})
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("scutil timeout did not cancel context")
	}
	if got.HTTPEnable || got.HTTPSEnable || got.SOCKSEnable {
		t.Fatalf("expected empty config on timeout, got %+v", got)
	}
}
