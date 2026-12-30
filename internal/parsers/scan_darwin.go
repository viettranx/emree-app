package parsers

import (
	"runtime"
	"slices"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const visionAccurate = 0 // VNRequestTextRecognitionLevelAccurate; the fast one does not know Vietnamese

type rectangle struct{ X, Y, Width, Height float64 } // CGRect

// scanWords are the languages asked for, or nil when this macOS cannot read Vietnamese from pictures.
var scanWords = sync.OnceValue(func() []string {
	for _, name := range []string{"Foundation", "Vision"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return nil
		}
	}
	class := objc.GetClass("VNRecognizeTextRequest")
	if class == 0 {
		return nil
	}
	defer pool()()
	request := objc.ID(class).Send(sel("new"))
	defer request.Send(sel("release"))
	if !objc.Send[bool](request, sel("respondsToSelector:"), sel("supportedRecognitionLanguagesAndReturnError:")) {
		return nil
	}
	request.Send(sel("setRecognitionLevel:"), visionAccurate)
	list := request.Send(sel("supportedRecognitionLanguagesAndReturnError:"), uintptr(0))
	var known []string
	for i := range objc.Send[uint64](list, sel("count")) {
		known = append(known, goString(list.Send(sel("objectAtIndex:"), i)))
	}
	if !slices.Contains(known, "vi-VT") {
		return nil
	}
	return []string{"vi-VT", "en-US"}
})

// ReadsScans tells whether this computer can read the words in a picture by itself.
func ReadsScans() bool { return scanWords() != nil }

// wordsIn reads the words in a JPEG or PNG with the text recognition that is part of macOS. Nothing leaves the computer.
// The places are parts of the width and of the height, with y growing upwards.
func wordsIn(picture []byte) ([]word, error) {
	languages := scanWords()
	if languages == nil || len(picture) == 0 {
		return nil, &Error{Code: CodeScanned}
	}
	defer pool()()
	wanted := objc.ID(objc.GetClass("NSMutableArray")).Send(sel("array"))
	for _, l := range languages {
		wanted.Send(sel("addObject:"), objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), l))
	}
	request := objc.ID(objc.GetClass("VNRecognizeTextRequest")).Send(sel("new"))
	defer request.Send(sel("release"))
	request.Send(sel("setRecognitionLevel:"), visionAccurate)
	request.Send(sel("setRecognitionLanguages:"), wanted)
	request.Send(sel("setUsesLanguageCorrection:"), true)

	data := objc.ID(objc.GetClass("NSData")).Send(sel("dataWithBytes:length:"), unsafe.Pointer(&picture[0]), len(picture))
	handler := objc.ID(objc.GetClass("VNImageRequestHandler")).Send(sel("alloc")).Send(sel("initWithData:options:"), data, objc.ID(objc.GetClass("NSDictionary")).Send(sel("dictionary")))
	defer handler.Send(sel("release"))
	if !objc.Send[bool](handler, sel("performRequests:error:"), objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), request), uintptr(0)) {
		return nil, &Error{Code: CodePicture}
	}
	found := request.Send(sel("results"))
	var out []word
	for i := range objc.Send[uint64](found, sel("count")) {
		one := found.Send(sel("objectAtIndex:"), i)
		best := one.Send(sel("topCandidates:"), 1).Send(sel("firstObject"))
		if best == 0 {
			continue
		}
		at := objc.Send[rectangle](one, sel("boundingBox"))
		out = append(out, word{goString(best.Send(sel("string"))), at.X, at.X + at.Width, at.Y, at.Y + at.Height})
	}
	return out, nil
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, sel("UTF8String"))
}

// pool collects what the system hands out until the returned function is called. A pool belongs to its thread: emptied on another one it ends the program.
func pool() func() {
	runtime.LockOSThread()
	p := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	return func() {
		p.Send(sel("drain"))
		runtime.UnlockOSThread()
	}
}
