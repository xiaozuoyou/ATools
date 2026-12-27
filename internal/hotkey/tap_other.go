//go:build !darwin || ios

package hotkey

import "time"

// Listener is a stub on platforms where double-Ctrl global listening is not yet implemented.
type Listener struct{}

func NewListener(_ time.Duration, _ func()) *Listener { return &Listener{} }
func NewModifierListener(_ time.Duration, _ Modifier, _ func()) *Listener {
	return &Listener{}
}
func (*Listener) SetModifier(Modifier) {}
func (*Listener) Start() error         { return ErrUnsupported }
func (*Listener) Active() bool         { return false }
func (*Listener) Stop()                {}
