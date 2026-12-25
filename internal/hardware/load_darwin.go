package hardware

import (
	"fmt"
	"io/fs"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// calls holds the functions of macOS for the load. ok is false when one is missing.
type calls struct {
	host       func() uint32
	statistics func(host uint32, flavor int32, out *[4]uint32, count *uint32) int32

	matching func(class string) uintptr
	services func(port uint32, matching uintptr, list *uint32) int32
	next     func(list uint32) uint32
	property func(entry uint32, key objc.ID, allocator uintptr, options uint32) objc.ID
	release  func(object uint32) int32

	figures, use objc.ID // names in the registry
	port         uint32
	ok           bool
}

var system = sync.OnceValue(func() (c calls) {
	defer func() {
		if recover() != nil { // purego's answer to a function that this macOS does not have
			c = calls{}
		}
	}()
	open := func(path string) uintptr {
		lib, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
		return lib
	}
	lib := open("/usr/lib/libSystem.B.dylib")
	kit := open("/System/Library/Frameworks/IOKit.framework/IOKit")
	open("/System/Library/Frameworks/Foundation.framework/Foundation")
	purego.RegisterLibFunc(&c.host, lib, "mach_host_self")
	purego.RegisterLibFunc(&c.statistics, lib, "host_statistics")
	purego.RegisterLibFunc(&c.matching, kit, "IOServiceMatching")
	purego.RegisterLibFunc(&c.services, kit, "IOServiceGetMatchingServices")
	purego.RegisterLibFunc(&c.next, kit, "IOIteratorNext")
	purego.RegisterLibFunc(&c.property, kit, "IORegistryEntryCreateCFProperty")
	purego.RegisterLibFunc(&c.release, kit, "IOObjectRelease")
	name := func(s string) objc.ID { // kept for good
		return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithUTF8String:"), s)
	}
	c.figures, c.use = name("PerformanceStatistics"), name("Device Utilization %")
	c.port, c.ok = c.host(), true
	return c
})

func readTicks(fs.FS) (ticks, error) {
	c := system()
	if !c.ok {
		return ticks{}, errUnsupported
	}
	const cpuLoad = 3 // HOST_CPU_LOAD_INFO: user, system, idle, nice
	var v [4]uint32
	n := uint32(len(v))
	if code := c.statistics(c.port, cpuLoad, &v, &n); code != 0 {
		return ticks{}, fmt.Errorf("host_statistics: %d", code)
	}
	busy := uint64(v[0]) + uint64(v[1]) + uint64(v[3])
	return ticks{busy, busy + uint64(v[2])}, nil
}

// readGPULoad asks the registry of devices, where the system publishes what Activity Monitor shows. The busiest card counts.
func readGPULoad(fs.FS) int {
	c := system()
	if !c.ok {
		return -1
	}
	var list uint32
	if c.services(0, c.matching("IOAccelerator"), &list) != 0 || list == 0 {
		return -1
	}
	defer c.release(list)
	most := -1
	for card := c.next(list); card != 0; card = c.next(list) {
		if figures := c.property(card, c.figures, 0, 0); figures != 0 {
			if n := figures.Send(objc.RegisterName("objectForKey:"), c.use); n != 0 {
				most = max(most, min(100, objc.Send[int](n, objc.RegisterName("integerValue"))))
			}
			figures.Send(objc.RegisterName("release"))
		}
		c.release(card)
	}
	return most
}
