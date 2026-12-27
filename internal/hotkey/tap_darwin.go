//go:build darwin && !ios

package hotkey

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cgSessionEventTap          uint32 = 1
	cgHeadInsertEventTap       uint32 = 0
	cgEventTapOptionListenOnly uint32 = 1

	cgEventKeyDown                uint32 = 10
	cgEventFlagsChanged           uint32 = 12
	cgEventTapDisabledByTimeout   uint32 = 0xFFFFFFFE
	cgEventTapDisabledByUserInput uint32 = 0xFFFFFFFF

	cgFlagShift     uint64 = 0x00020000
	cgFlagControl   uint64 = 0x00040000
	cgFlagAlternate uint64 = 0x00080000
	cgFlagCommand   uint64 = 0x00100000
	cgAllModsMask   uint64 = cgFlagShift | cgFlagControl | cgFlagAlternate | cgFlagCommand
)

func cgFlagForModifier(mod Modifier) uint64 {
	switch mod {
	case ModOption:
		return cgFlagAlternate
	case ModShift:
		return cgFlagShift
	case ModCmd:
		return cgFlagCommand
	default:
		return cgFlagControl
	}
}

var (
	darwinInitOnce sync.Once
	darwinInitErr  error

	cgEventTapCreate              func(location, place, options uint32, eventsOfInterest uint64, callback, userInfo uintptr) uintptr
	cgEventTapEnable              func(tap uintptr, enable bool)
	cgEventGetFlags               func(event uintptr) uint64
	cfMachPortCreateRunLoopSource func(allocator, port uintptr, order int) uintptr
	cfMachPortInvalidate          func(port uintptr)
	cfRunLoopGetMain              func() uintptr
	cfRunLoopAddSource            func(rl, source, mode uintptr)
	cfRunLoopRemoveSource         func(rl, source, mode uintptr)
	cfRelease                     func(cf uintptr)
	kCFRunLoopCommonModes         uintptr

	tapCallbackOnce sync.Once
	tapCallbackPtr  uintptr
	activeMu        sync.Mutex
	activeListener  *Listener
)

func initDarwin() error {
	darwinInitOnce.Do(func() {
		libCG, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
		if err != nil {
			darwinInitErr = fmt.Errorf("dlopen CoreGraphics: %w", err)
			return
		}
		libCF, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY)
		if err != nil {
			darwinInitErr = fmt.Errorf("dlopen CoreFoundation: %w", err)
			return
		}
		purego.RegisterLibFunc(&cgEventTapCreate, libCG, "CGEventTapCreate")
		purego.RegisterLibFunc(&cgEventTapEnable, libCG, "CGEventTapEnable")
		purego.RegisterLibFunc(&cgEventGetFlags, libCG, "CGEventGetFlags")
		purego.RegisterLibFunc(&cfMachPortCreateRunLoopSource, libCF, "CFMachPortCreateRunLoopSource")
		purego.RegisterLibFunc(&cfMachPortInvalidate, libCF, "CFMachPortInvalidate")
		purego.RegisterLibFunc(&cfRunLoopGetMain, libCF, "CFRunLoopGetMain")
		purego.RegisterLibFunc(&cfRunLoopAddSource, libCF, "CFRunLoopAddSource")
		purego.RegisterLibFunc(&cfRunLoopRemoveSource, libCF, "CFRunLoopRemoveSource")
		purego.RegisterLibFunc(&cfRelease, libCF, "CFRelease")

		sym, err := purego.Dlsym(libCF, "kCFRunLoopCommonModes")
		if err != nil {
			darwinInitErr = fmt.Errorf("dlsym kCFRunLoopCommonModes: %w", err)
			return
		}
		kCFRunLoopCommonModes = **(**uintptr)(unsafe.Pointer(&sym))
	})
	return darwinInitErr
}

func eventTapCallback() uintptr {
	tapCallbackOnce.Do(func() {
		tapCallbackPtr = purego.NewCallback(func(_ uintptr, rawType uintptr, event uintptr, _ uintptr) uintptr {
			activeMu.Lock()
			l := activeListener
			activeMu.Unlock()
			if l == nil {
				return event
			}
			l.handleEvent(uint32(rawType), event)
			return event
		})
	})
	return tapCallbackPtr
}

// Listener attaches a read-only macOS CGEventTap to the main CFRunLoop to detect
// global and local double-tap modifier presses without cgo.
type Listener struct {
	mu       sync.Mutex
	detector *DoubleCtrlDetector
	mod      Modifier
	onToggle func()
	tap      uintptr
	source   uintptr
}

// NewListener creates a new double-Ctrl listener. Call Start on the main thread
// (e.g. inside mygo.App.WhenReady).
func NewListener(interval time.Duration, onToggle func()) *Listener {
	return NewModifierListener(interval, ModCtrl, onToggle)
}

// NewModifierListener creates a double-tap listener for mod (Ctrl/Option/Shift/Cmd).
func NewModifierListener(interval time.Duration, mod Modifier, onToggle func()) *Listener {
	if mod == "" {
		mod = ModCtrl
	}
	return &Listener{
		detector: NewDoubleCtrlDetector(interval),
		mod:      mod,
		onToggle: onToggle,
	}
}

// SetModifier changes which modifier key is watched for double-taps, taking effect immediately.
func (l *Listener) SetModifier(mod Modifier) {
	if mod == "" {
		mod = ModCtrl
	}
	l.mu.Lock()
	l.mod = mod
	l.mu.Unlock()
	l.detector.Reset()
}

// Start installs the read-only event tap. Returns ErrPermissionDenied when macOS
// Input Monitoring / Accessibility permission has not been granted yet.
func (l *Listener) Start() error {
	if err := initDarwin(); err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tap != 0 {
		return nil
	}

	mask := uint64(1<<cgEventFlagsChanged) | uint64(1<<cgEventKeyDown)
	tap := cgEventTapCreate(
		cgSessionEventTap,
		cgHeadInsertEventTap,
		cgEventTapOptionListenOnly,
		mask,
		eventTapCallback(),
		0,
	)
	if tap == 0 {
		return ErrPermissionDenied
	}

	source := cfMachPortCreateRunLoopSource(0, tap, 0)
	if source == 0 {
		cfMachPortInvalidate(tap)
		cfRelease(tap)
		return fmt.Errorf("hotkey: failed to create CFRunLoopSource")
	}

	l.tap = tap
	l.source = source
	l.detector.Reset()

	activeMu.Lock()
	activeListener = l
	activeMu.Unlock()

	cfRunLoopAddSource(cfRunLoopGetMain(), source, kCFRunLoopCommonModes)
	cgEventTapEnable(tap, true)
	return nil
}

// Active reports whether the event tap is currently installed and listening.
func (l *Listener) Active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tap != 0
}

// Stop removes and releases the event tap. Safe to call multiple times.
func (l *Listener) Stop() {
	l.mu.Lock()
	tap := l.tap
	source := l.source
	l.tap = 0
	l.source = 0
	l.mu.Unlock()

	activeMu.Lock()
	if activeListener == l {
		activeListener = nil
	}
	activeMu.Unlock()

	if source != 0 {
		cfRunLoopRemoveSource(cfRunLoopGetMain(), source, kCFRunLoopCommonModes)
		cfRelease(source)
	}
	if tap != 0 {
		cgEventTapEnable(tap, false)
		cfMachPortInvalidate(tap)
		cfRelease(tap)
	}
}

func (l *Listener) handleEvent(eventType uint32, event uintptr) {
	switch eventType {
	case cgEventTapDisabledByTimeout, cgEventTapDisabledByUserInput:
		l.mu.Lock()
		tap := l.tap
		l.mu.Unlock()
		if tap != 0 {
			cgEventTapEnable(tap, true)
		}
		l.detector.Reset()

	case cgEventKeyDown:
		l.detector.OnOtherKey()

	case cgEventFlagsChanged:
		l.mu.Lock()
		targetFlag := cgFlagForModifier(l.mod)
		l.mu.Unlock()
		flags := cgEventGetFlags(event)
		targetDown := (flags & targetFlag) != 0
		otherMods := (flags & (cgAllModsMask &^ targetFlag)) != 0
		if l.detector.OnFlagsChanged(targetDown, otherMods, time.Now()) && l.onToggle != nil {
			l.onToggle()
		}
	}
}
