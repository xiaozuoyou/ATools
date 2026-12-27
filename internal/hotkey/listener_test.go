package hotkey

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestModifierPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var flags atomic.Uint64
		var count atomic.Int64
		listener := NewListener(300*time.Millisecond, func() { count.Add(1) })
		listener.readFlags = func() uint64 { return flags.Load() }
		start := func() {
			if err := listener.Start(); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		start()
		defer listener.Stop()
		sample := func(value uint64, duration time.Duration) {
			flags.Store(value)
			time.Sleep(duration)
			synctest.Wait()
		}
		tap := func(value uint64) { sample(value, 60*time.Millisecond); sample(0, 60*time.Millisecond) }
		for index, key := range []struct {
			mod  Modifier
			mask uint64
		}{{ModCtrl, 1 << 18}, {ModOption, 1 << 19}, {ModShift, 1 << 17}, {ModCmd, 1 << 20}} {
			listener.SetModifier(key.mod)
			tap(key.mask)
			sample(0, 320*time.Millisecond)
			tap(key.mask)
			sample(key.mask, 500*time.Millisecond)
			sample(0, 60*time.Millisecond)
			sample(key.mask|1<<17|1<<18, 60*time.Millisecond)
			tap(key.mask)
			tap(key.mask)
			if toggles := int(count.Load()); toggles != index {
				t.Fatalf("%s: unexpected toggle count %d", key.mod, toggles)
			}
			tap(key.mask)
			if toggles := int(count.Load()); toggles != index+1 {
				t.Fatalf("%s: expected one more toggle, got %d", key.mod, toggles)
			}
			tap(key.mask)
		}
		listener.SetModifier(ModCtrl)
		tap(1 << 18)
		listener.Stop()
		tap(1 << 18)
		start()
		tap(1 << 18)
		if toggles := int(count.Load()); toggles != 4 {
			t.Fatalf("stale tap after switch or restart: %d", toggles)
		}
		tap(1 << 18)
		if toggles := int(count.Load()); toggles != 5 {
			t.Fatalf("restart: got %d toggles", toggles)
		}
	})
}

func TestListenerStartErrorAndLifecycle(t *testing.T) {
	var loadCalls atomic.Int32
	fail := true
	listener := NewListener(300*time.Millisecond, nil)
	listener.loadFlags = func() (func() uint64, error) {
		loadCalls.Add(1)
		if fail {
			return nil, ErrUnsupported
		}
		return func() uint64 { return 0 }, nil
	}

	// Stop before Start is a safe no-op.
	listener.Stop()
	if listener.Active() {
		t.Fatal("listener should not be active before Start")
	}

	// Start propagates loader error and leaves listener inactive.
	if err := listener.Start(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Start error = %v, want ErrUnsupported", err)
	}
	if listener.Active() {
		t.Fatal("listener must remain inactive after failed Start")
	}

	// Retry succeeds and subsequent Start calls are idempotent.
	fail = false
	if err := listener.Start(); err != nil {
		t.Fatalf("retry Start failed: %v", err)
	}
	if !listener.Active() {
		t.Fatal("listener should be active after Start")
	}
	if err := listener.Start(); err != nil {
		t.Fatalf("second Start failed: %v", err)
	}
	if loadCalls.Load() != 2 {
		t.Fatalf("loadCalls = %d, want 2", loadCalls.Load())
	}

	listener.Stop()
	listener.Stop()
	if listener.Active() {
		t.Fatal("listener should be inactive after Stop")
	}
}
