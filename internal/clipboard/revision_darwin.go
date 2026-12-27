package clipboard

import (
	"strconv"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadAppKitOnce sync.Once

func SystemRevision() func() string {
	loadAppKitOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	})
	boot, _ := syscall.Sysctl("kern.bootsessionuuid")
	boardClass := objc.ID(objc.GetClass("NSPasteboard"))
	general := objc.RegisterName("generalPasteboard")
	count := objc.RegisterName("changeCount")
	return func() string {
		if boardClass == 0 {
			return ""
		}
		board := boardClass.Send(general)
		if board == 0 {
			return ""
		}
		return boot + ":" + strconv.Itoa(objc.Send[int](board, count))
	}
}
