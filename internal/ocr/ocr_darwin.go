//go:build darwin

package ocr

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const recognitionLevelAccurate int64 = 0

type cgRect struct {
	X, Y, W, H float64
}

var loadVision = sync.OnceValue(func() bool {
	for _, name := range []string{"Foundation", "CoreImage", "Vision"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return false
		}
	}
	return objc.GetClass("VNRecognizeTextRequest") != 0 && objc.GetClass("VNImageRequestHandler") != 0
})

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func send(receiver objc.ID, selector string, args ...any) objc.ID {
	return receiver.Send(objc.RegisterName(selector), args...)
}

func recognizeBytes(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", ErrInvalidImage
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !loadVision() {
		return "", ErrUnsupportedPlatform
	}

	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")

	data := send(class("NSData"), "dataWithBytes:length:", unsafe.SliceData(raw), len(raw))
	runtime.KeepAlive(raw)
	if data == 0 {
		return "", ErrInvalidImage
	}

	source := send(class("CIImage"), "imageWithData:", data)
	if source == 0 {
		return "", ErrInvalidImage
	}

	orientKey := send(class("NSString"), "stringWithUTF8String:", "Orientation")
	orientation := send(send(send(source, "properties"), "objectForKey:", orientKey), "intValue")
	if orientation > 1 && orientation <= 8 {
		source = send(source, "imageByApplyingOrientation:", int32(orientation))
	}

	options := send(class("NSDictionary"), "dictionary")
	handler := send(send(class("VNImageRequestHandler"), "alloc"), "initWithCIImage:options:", source, options)
	if handler == 0 {
		return "", ErrInvalidImage
	}
	defer send(handler, "release")

	request := send(class("VNRecognizeTextRequest"), "new")
	if request == 0 {
		return "", ErrRecognitionFailed
	}
	defer send(request, "release")

	send(request, "setRecognitionLevel:", recognitionLevelAccurate)
	send(request, "setUsesLanguageCorrection:", true)

	langs := send(class("NSMutableArray"), "arrayWithCapacity:", uintptr(2))
	send(langs, "addObject:", send(class("NSString"), "stringWithUTF8String:", "zh-Hans"))
	send(langs, "addObject:", send(class("NSString"), "stringWithUTF8String:", "en-US"))
	send(request, "setRecognitionLanguages:", langs)

	requests := send(class("NSArray"), "arrayWithObject:", request)
	var nsErr objc.ID
	ok := objc.Send[bool](handler, objc.RegisterName("performRequests:error:"), requests, uintptr(unsafe.Pointer(&nsErr)))
	runtime.KeepAlive(&nsErr)
	if !ok {
		if msg := errorDescription(nsErr); msg != "" {
			return "", fmt.Errorf("%w：%s", ErrRecognitionFailed, msg)
		}
		return "", ErrRecognitionFailed
	}

	results := send(request, "results")
	if results == 0 {
		return "", ErrNoText
	}
	count := objc.Send[uintptr](results, objc.RegisterName("count"))
	if count == 0 {
		return "", ErrNoText
	}

	blocks := make([]TextBlock, 0, count)
	selObjAtIdx := objc.RegisterName("objectAtIndex:")
	selTopCand := objc.RegisterName("topCandidates:")
	selCount := objc.RegisterName("count")
	selString := objc.RegisterName("string")
	selUTF8 := objc.RegisterName("UTF8String")
	selBBox := objc.RegisterName("boundingBox")

	for i := range count {
		obs := results.Send(selObjAtIdx, i)
		if obs == 0 {
			continue
		}
		candidates := obs.Send(selTopCand, uintptr(1))
		if candidates == 0 || objc.Send[uintptr](candidates, selCount) == 0 {
			continue
		}
		top := candidates.Send(selObjAtIdx, uintptr(0))
		if top == 0 {
			continue
		}
		strObj := top.Send(selString)
		if strObj == 0 {
			continue
		}
		text := objc.Send[string](strObj, selUTF8)
		if strings.TrimSpace(text) == "" {
			continue
		}
		box := objc.Send[cgRect](obs, selBBox)
		blocks = append(blocks, TextBlock{
			Text: text,
			X:    box.X,
			Y:    box.Y,
			W:    box.W,
			H:    box.H,
		})
	}

	formatted := FormatBlocks(blocks)
	if formatted == "" {
		return "", ErrNoText
	}
	return formatted, nil
}

func errorDescription(nsErr objc.ID) string {
	if nsErr == 0 {
		return ""
	}
	desc := send(nsErr, "localizedDescription")
	if desc == 0 {
		return ""
	}
	return strings.TrimSpace(objc.Send[string](desc, objc.RegisterName("UTF8String")))
}
