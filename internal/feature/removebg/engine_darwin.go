package removebg

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var releaseBuffer func(objc.ID)

var loadVision = sync.OnceValue(func() bool {
	for _, name := range []string{"AppKit", "CoreImage", "Vision"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return false
		}
	}
	purego.RegisterLibFunc(&releaseBuffer, purego.RTLD_DEFAULT, "CFRelease")
	return objc.GetClass("VNGenerateForegroundInstanceMaskRequest") != 0
})

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func send(receiver objc.ID, selector string, args ...any) objc.ID {
	return receiver.Send(objc.RegisterName(selector), args...)
}

func cutout(raw []byte) ([]byte, []byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !loadVision() {
		return nil, nil, errors.New("去除背景需要 macOS 14 或更高版本")
	}
	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	data := send(class("NSData"), "dataWithBytes:length:", unsafe.SliceData(raw), len(raw))
	source := send(class("CIImage"), "imageWithData:", data)
	if source == 0 {
		return nil, nil, errors.New("无法读取图片")
	}
	key := send(class("NSString"), "stringWithUTF8String:", "Orientation")
	orientation := send(send(send(source, "properties"), "objectForKey:", key), "intValue")
	if orientation > 1 && orientation <= 8 {
		source = send(source, "imageByApplyingOrientation:", int32(orientation))
	}
	options := send(class("NSDictionary"), "dictionary")
	handler := send(send(class("VNImageRequestHandler"), "alloc"), "initWithCIImage:options:", source, options)
	defer send(handler, "release")
	request := send(class("VNGenerateForegroundInstanceMaskRequest"), "new")
	defer send(request, "release")
	requests := send(class("NSArray"), "arrayWithObject:", request)
	if !objc.Send[bool](handler, objc.RegisterName("performRequests:error:"), requests, uintptr(0)) {
		return nil, nil, errors.New("系统无法处理这张图片")
	}
	observation := send(send(request, "results"), "firstObject")
	instances := send(observation, "allInstances")
	if send(instances, "count") == 0 {
		return nil, nil, errors.New("未识别到主体")
	}
	buffer := send(observation, "generateMaskedImageOfInstances:fromRequestHandler:croppedToInstancesExtent:error:", instances, handler, false, uintptr(0))
	if buffer == 0 {
		return nil, nil, errors.New("生成蒙版失败")
	}
	defer releaseBuffer(buffer)
	result := send(class("CIImage"), "imageWithCVPixelBuffer:", buffer)
	if orientation > 1 && orientation <= 8 {
		raw = encodePNG(source, options)
	}
	output := encodePNG(result, options)
	if len(output) == 0 || len(raw) == 0 {
		return nil, nil, errors.New("生成 PNG 失败")
	}
	return raw, output, nil
}

func encodePNG(result, options objc.ID) []byte {
	const pngFileType = uintptr(4)
	bitmap := send(send(class("NSBitmapImageRep"), "alloc"), "initWithCIImage:", result)
	defer send(bitmap, "release")
	encoded := send(bitmap, "representationUsingType:properties:", pngFileType, options)
	size := send(encoded, "length")
	if size == 0 {
		return nil
	}
	output := make([]byte, size)
	send(encoded, "getBytes:length:", unsafe.SliceData(output), size)
	return output
}
