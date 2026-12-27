package clipboard

import (
	"strconv"
	"syscall"

	"github.com/ebitengine/purego/objc"
)

func SystemRevision() func() string {
	boot, _ := syscall.Sysctl("kern.bootsessionuuid")
	boardClass := objc.ID(objc.GetClass("NSPasteboard"))
	general := objc.RegisterName("generalPasteboard")
	count := objc.RegisterName("changeCount")
	return func() string {
		board := boardClass.Send(general)
		if board == 0 {
			return ""
		}
		return boot + ":" + strconv.Itoa(objc.Send[int](board, count))
	}
}
