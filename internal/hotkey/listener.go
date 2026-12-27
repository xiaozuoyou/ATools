package hotkey

import (
	"sync"
	"time"
)

const (
	pollInterval           = 20 * time.Millisecond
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

type Listener struct {
	mu        sync.Mutex
	detector  *DoubleCtrlDetector
	mask      uint64
	loadFlags func() (func() uint64, error)
	readFlags func() uint64
	onToggle  func()
	stop      chan struct{}
}

func NewListener(interval time.Duration, onToggle func()) *Listener {
	return NewModifierListener(interval, ModCtrl, onToggle)
}

func NewModifierListener(interval time.Duration, mod Modifier, onToggle func()) *Listener {
	return &Listener{detector: NewDoubleCtrlDetector(interval), mask: cgFlagForModifier(mod), onToggle: onToggle}
}

func (listener *Listener) SetModifier(mod Modifier) {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	listener.mask = cgFlagForModifier(mod)
	listener.detector.Reset()
}

func (listener *Listener) Start() error {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	if listener.stop != nil {
		return nil
	}
	if listener.readFlags == nil {
		loader := listener.loadFlags
		if loader == nil {
			loader = systemFlagsReader
		}
		read, err := loader()
		if err != nil {
			return err
		}
		listener.readFlags = read
	}
	listener.detector.Reset()
	listener.stop = make(chan struct{})
	go listener.poll(listener.stop)
	return nil
}

func (listener *Listener) poll(stop chan struct{}) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			listener.mu.Lock()
			if listener.stop != stop {
				listener.mu.Unlock()
				return
			}
			flags := listener.readFlags() & cgAllModsMask
			toggle := listener.detector.OnFlagsChanged(flags&listener.mask != 0, flags&^listener.mask != 0, time.Now())
			listener.mu.Unlock()
			if toggle && listener.onToggle != nil {
				listener.onToggle()
			}
		}
	}
}

func (listener *Listener) Active() bool {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	return listener.stop != nil
}

func (listener *Listener) Stop() {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	if listener.stop != nil {
		close(listener.stop)
		listener.stop = nil
	}
}
