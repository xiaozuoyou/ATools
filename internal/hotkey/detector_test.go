package hotkey

import (
	"testing"
	"time"
)

func TestDoubleCtrlDetectorTriggersWithinInterval(t *testing.T) {
	d := NewDoubleCtrlDetector(300 * time.Millisecond)
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	// Tap 1: 0ms -> 60ms
	if d.OnFlagsChanged(true, false, base) {
		t.Fatal("unexpected trigger on tap 1 down")
	}
	if d.OnFlagsChanged(false, false, base.Add(60*time.Millisecond)) {
		t.Fatal("unexpected trigger on tap 1 up")
	}

	// Tap 2: 200ms -> 260ms (gap = 140ms <= 300ms)
	if d.OnFlagsChanged(true, false, base.Add(200*time.Millisecond)) {
		t.Fatal("unexpected trigger on tap 2 down")
	}
	if !d.OnFlagsChanged(false, false, base.Add(260*time.Millisecond)) {
		t.Fatal("expected trigger on tap 2 up")
	}

	// Tap 3 immediately after must NOT double-trigger.
	if d.OnFlagsChanged(true, false, base.Add(340*time.Millisecond)) {
		t.Fatal("unexpected trigger on tap 3 down")
	}
	if d.OnFlagsChanged(false, false, base.Add(390*time.Millisecond)) {
		t.Fatal("triple tap should not trigger twice")
	}
}

func TestDoubleCtrlDetectorIgnoresSlowTapsAndCombos(t *testing.T) {
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	t.Run("gap exceeds interval", func(t *testing.T) {
		d := NewDoubleCtrlDetector(300 * time.Millisecond)
		d.OnFlagsChanged(true, false, base)
		d.OnFlagsChanged(false, false, base.Add(50*time.Millisecond))
		d.OnFlagsChanged(true, false, base.Add(400*time.Millisecond)) // gap 350ms > 300ms
		if d.OnFlagsChanged(false, false, base.Add(450*time.Millisecond)) {
			t.Fatal("slow double tap should not trigger")
		}
	})

	t.Run("ctrl+c twice ignored", func(t *testing.T) {
		d := NewDoubleCtrlDetector(300 * time.Millisecond)
		d.OnFlagsChanged(true, false, base)
		d.OnOtherKey()
		d.OnFlagsChanged(false, false, base.Add(50*time.Millisecond))
		d.OnFlagsChanged(true, false, base.Add(150*time.Millisecond))
		d.OnOtherKey()
		if d.OnFlagsChanged(false, false, base.Add(200*time.Millisecond)) {
			t.Fatal("Ctrl+C twice must not trigger")
		}
	})

	t.Run("key between taps ignored", func(t *testing.T) {
		d := NewDoubleCtrlDetector(300 * time.Millisecond)
		d.OnFlagsChanged(true, false, base)
		d.OnFlagsChanged(false, false, base.Add(40*time.Millisecond))
		d.OnOtherKey()
		d.OnFlagsChanged(true, false, base.Add(120*time.Millisecond))
		if d.OnFlagsChanged(false, false, base.Add(160*time.Millisecond)) {
			t.Fatal("Ctrl -> key -> Ctrl must not trigger")
		}
	})

	t.Run("other modifier combo ignored", func(t *testing.T) {
		d := NewDoubleCtrlDetector(300 * time.Millisecond)
		d.OnFlagsChanged(true, false, base)
		d.OnFlagsChanged(true, true, base.Add(20*time.Millisecond))
		d.OnFlagsChanged(false, false, base.Add(60*time.Millisecond))
		d.OnFlagsChanged(true, false, base.Add(140*time.Millisecond))
		if d.OnFlagsChanged(false, false, base.Add(190*time.Millisecond)) {
			t.Fatal("Ctrl+Shift then Ctrl must not trigger")
		}
	})

	t.Run("long hold ignored", func(t *testing.T) {
		d := NewDoubleCtrlDetector(300 * time.Millisecond)
		d.OnFlagsChanged(true, false, base)
		d.OnFlagsChanged(false, false, base.Add(600*time.Millisecond))
		d.OnFlagsChanged(true, false, base.Add(700*time.Millisecond))
		if d.OnFlagsChanged(false, false, base.Add(750*time.Millisecond)) {
			t.Fatal("long hold then tap must not trigger")
		}
	})
}
