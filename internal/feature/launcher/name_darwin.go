package launcherfeature

import (
	"runtime"

	"github.com/ebitengine/purego/objc"
)

func init() { localizedName = finderName }

func finderName(path string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	manager := objc.ID(objc.GetClass("NSFileManager")).Send(objc.RegisterName("defaultManager"))
	value := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), path)
	url := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), value)
	item := objc.ID(objc.GetClass("NSMetadataItem")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithURL:"), url)
	if item != 0 {
		defer item.Send(objc.RegisterName("release"))
		key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "kMDItemDisplayName")
		if title := item.Send(objc.RegisterName("valueForAttribute:"), key); title != 0 {
			return objc.Send[string](title, objc.RegisterName("UTF8String"))
		}
	}
	name := manager.Send(objc.RegisterName("displayNameAtPath:"), value)
	if name == 0 {
		return ""
	}
	return objc.Send[string](name, objc.RegisterName("UTF8String"))
}
