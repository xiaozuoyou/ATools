package hotkey

import (
	"errors"
	"sync"
	"time"
)

const (
	DefaultDoubleCtrlInterval = 300 * time.Millisecond
	DefaultMaxHoldDuration    = 400 * time.Millisecond
)

// Modifier selects which modifier key triggers a double-tap wake action.
type Modifier string

const (
	ModCtrl   Modifier = "ctrl"
	ModOption Modifier = "option"
	ModShift  Modifier = "shift"
	ModCmd    Modifier = "cmd"
)

// ModifierFromTriggerMode maps a config trigger_mode string to a Modifier.
func ModifierFromTriggerMode(mode string) (Modifier, bool) {
	switch mode {
	case "double_ctrl":
		return ModCtrl, true
	case "double_option":
		return ModOption, true
	case "double_shift":
		return ModShift, true
	case "double_cmd":
		return ModCmd, true
	default:
		return "", false
	}
}

// ErrPermissionDenied indicates the OS blocked global keyboard monitoring until
// the user grants Input Monitoring / Accessibility permission.
var ErrPermissionDenied = errors.New("hotkey: input monitoring permission required")

// ErrUnsupported indicates global double-Ctrl listening is not implemented on this OS.
var ErrUnsupported = errors.New("hotkey: double-ctrl listener unsupported on this platform")

// DoubleCtrlDetector recognizes two clean Control key taps (left or right Ctrl)
// within Interval while ignoring Ctrl+key combos, Ctrl+modifier combos, and long holds.
type DoubleCtrlDetector struct {
	mu       sync.Mutex
	interval time.Duration
	maxHold  time.Duration

	ctrlDown  bool
	dirty     bool
	downAt    time.Time
	lastTapUp time.Time
}

// NewDoubleCtrlDetector creates a detector with the given max inter-tap interval.
func NewDoubleCtrlDetector(interval time.Duration) *DoubleCtrlDetector {
	if interval <= 0 {
		interval = DefaultDoubleCtrlInterval
	}
	return &DoubleCtrlDetector{
		interval: interval,
		maxHold:  DefaultMaxHoldDuration,
	}
}

// OnFlagsChanged feeds a modifier-flags state update and reports whether a double-Ctrl
// tap just completed.
func (d *DoubleCtrlDetector) OnFlagsChanged(ctrlDown, otherMods bool, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if otherMods {
		if ctrlDown || d.ctrlDown {
			d.dirty = true
		}
		d.lastTapUp = time.Time{}
		if !ctrlDown {
			d.ctrlDown = false
			d.dirty = false
		}
		return false
	}

	if ctrlDown {
		if !d.ctrlDown {
			d.ctrlDown = true
			d.dirty = false
			d.downAt = now
		}
		return false
	}

	// ctrlDown == false: Control was released (or never held).
	if !d.ctrlDown {
		return false
	}
	d.ctrlDown = false

	dirty := d.dirty
	d.dirty = false
	hold := now.Sub(d.downAt)
	if dirty || hold < 0 || hold > d.maxHold {
		d.lastTapUp = time.Time{}
		return false
	}

	if !d.lastTapUp.IsZero() && d.downAt.Sub(d.lastTapUp) <= d.interval {
		d.lastTapUp = time.Time{}
		return true
	}

	d.lastTapUp = now
	return false
}

// OnOtherKey records that a regular (non-modifier) key was pressed, cancelling any
// in-progress Ctrl tap or double-tap sequence (e.g. Ctrl+C, or Ctrl -> A -> Ctrl).
func (d *DoubleCtrlDetector) OnOtherKey() {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.ctrlDown {
		d.dirty = true
	}
	d.lastTapUp = time.Time{}
}

// Reset clears internal state.
func (d *DoubleCtrlDetector) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.ctrlDown = false
	d.dirty = false
	d.downAt = time.Time{}
	d.lastTapUp = time.Time{}
}
