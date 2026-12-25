package pdf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type (
	point struct{ X, Y float64 }
	size  struct{ Width, Height float64 }
	rect  struct {
		Origin point
		Size   size
	}
)

const (
	pageWidth, pageHeight = 595.28, 841.89 // A4 in points
	margin                = 40.0
	fromStart             = 0 // NSPrintingPaginationModeAutomatic
	fitWidth              = 1 // NSPrintingPaginationModeFit
	noDock                = 2 // NSApplicationActivationPolicyProhibited
)

func init() {
	if len(os.Args) == 3 && os.Args[1] == "worker" && os.Args[2] == "pdf" {
		runtime.LockOSThread() // WebKit works only on the first thread, which runs init and main
	}
}

// Ready tells whether this computer can make a PDF.
func Ready() bool { return true }

// print uses the WebKit that is part of macOS, in a process of its own: a strange page cannot take the app down.
func print(ctx context.Context, page []byte) ([]byte, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "print-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	order, err := json.Marshal(job{HTML: string(page), To: filepath.Join(dir, "out.pdf")})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, self, "worker", "pdf")
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir} // WebKit keeps nothing of the page
	if err := run(cmd, order); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "out.pdf"))
}

type job struct {
	HTML string `json:"html"`
	To   string `json:"to"`
}

// RunChild prints one page. The app calls it in a process of its own, as "worker pdf".
func RunChild(stdin io.Reader, _ io.Writer) error {
	time.AfterFunc(longest, func() { os.Exit(4) }) // also when the app that started it is gone
	var j job
	if err := json.NewDecoder(stdin).Decode(&j); err != nil {
		return err
	}
	for _, name := range []string{"AppKit", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return err
		}
	}
	app := class("NSApplication").Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), noDock)
	app.Send(sel("finishLaunching"))

	loaded, printed, good := false, false, false
	made, err := objc.RegisterClass("PagePrinter", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("webView:didFinishNavigation:"), Fn: func(objc.ID, objc.SEL, objc.ID, objc.ID) { loaded = true }},
		{Cmd: sel("printed:success:context:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, ok bool, _ unsafe.Pointer) { printed, good = true, ok }},
	})
	if err != nil {
		return err
	}
	watcher := objc.ID(made).Send(sel("new"))

	setup := class("WKWebViewConfiguration").Send(sel("new"))
	setup.Send(sel("defaultWebpagePreferences")).Send(sel("setAllowsContentJavaScript:"), false)
	if look := setup.Send(sel("preferences")); objc.Send[bool](look, sel("respondsToSelector:"), sel("setShouldPrintBackgrounds:")) { // macOS 13.3
		look.Send(sel("setShouldPrintBackgrounds:"), true)
	}
	setup.Send(sel("setWebsiteDataStore:"), class("WKWebsiteDataStore").Send(sel("nonPersistentDataStore")))
	frame := rect{Size: size{pageWidth, pageHeight}}
	view := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), frame, setup)
	view.Send(sel("setNavigationDelegate:"), watcher)
	window := class("NSWindow").Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), frame, uint(0), uint(2), false)
	window.Send(sel("setContentView:"), view)
	view.Send(sel("loadHTMLString:baseURL:"), text(j.HTML), objc.ID(0))
	if !until(&loaded) {
		return errors.New("the page did not load")
	}

	info := class("NSPrintInfo").Send(sel("alloc")).Send(sel("initWithDictionary:"), class("NSDictionary").Send(sel("dictionary")))
	info.Send(sel("setPaperSize:"), size{pageWidth, pageHeight})
	info.Send(sel("setHorizontalPagination:"), fitWidth)
	info.Send(sel("setVerticalPagination:"), fromStart)
	info.Send(sel("setHorizontallyCentered:"), false)
	info.Send(sel("setVerticallyCentered:"), false)
	for _, side := range []string{"Left", "Right", "Top", "Bottom"} {
		info.Send(sel("set"+side+"Margin:"), margin)
	}
	info.Send(sel("setJobDisposition:"), text("NSPrintSaveJob"))
	info.Send(sel("dictionary")).Send(sel("setObject:forKey:"), class("NSURL").Send(sel("fileURLWithPath:"), text(j.To)), text("NSJobSavingURL"))
	work := view.Send(sel("printOperationWithPrintInfo:"), info)
	work.Send(sel("setShowsPrintPanel:"), false)
	work.Send(sel("setShowsProgressPanel:"), false)
	work.Send(sel("view")).Send(sel("setFrame:"), frame)
	work.Send(sel("runOperationModalForWindow:delegate:didRunSelector:contextInfo:"), window, watcher, sel("printed:success:context:"), unsafe.Pointer(nil))
	if !until(&printed) || !good {
		return fmt.Errorf("printed: %v, good: %v", printed, good)
	}
	return nil
}

// until lets the system work until done is set.
func until(done *bool) bool {
	loop := class("NSRunLoop").Send(sel("currentRunLoop"))
	mode := text("kCFRunLoopDefaultMode")
	for end := time.Now().Add(longest); !*done && time.Now().Before(end); {
		loop.Send(sel("runMode:beforeDate:"), mode, class("NSDate").Send(sel("dateWithTimeIntervalSinceNow:"), 0.05))
	}
	return *done
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func sel(name string) objc.SEL  { return objc.RegisterName(name) }
func text(s string) objc.ID     { return class("NSString").Send(sel("stringWithUTF8String:"), s) }

// fromWord lets macOS turn a Word file into a page. It keeps fonts, colours and tables, but no pictures.
func fromWord(ctx context.Context, file []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/textutil", "-stdin", "-format", "docx", "-convert", "html", "-encoding", "UTF-8", "-stdout")
	cmd.Env = []string{}
	return output(cmd, file)
}
