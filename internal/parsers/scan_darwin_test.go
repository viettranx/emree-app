package parsers

import (
	"runtime"
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// A pool that is emptied on another thread than its own ends the program, so its goroutine must not move in between.
func TestAPoolStaysOnItsThread(t *testing.T) {
	ReadsScans() // loads the library
	if objc.GetClass("NSAutoreleasePool") == 0 {
		t.Skip("no Foundation")
	}
	var all sync.WaitGroup
	for range 64 {
		all.Go(func() {
			for range 100 {
				done := pool()
				objc.ID(objc.GetClass("NSMutableArray")).Send(sel("array"))
				runtime.Gosched()
				done()
			}
		})
	}
	all.Wait()
}
