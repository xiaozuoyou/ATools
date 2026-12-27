//go:build darwin && !ios

package hotkey

import (
	"sync"

	"github.com/ebitengine/purego"
)

var systemFlagsReader = sync.OnceValues(func() (func() uint64, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
	if err != nil {
		return nil, err
	}
	symbol, err := purego.Dlsym(lib, "CGEventSourceFlagsState")
	if err != nil {
		return nil, err
	}
	var flagsState func(int32) uint64
	purego.RegisterFunc(&flagsState, symbol)
	const combinedSessionState = 0
	return func() uint64 { return flagsState(combinedSessionState) }, nil
})
