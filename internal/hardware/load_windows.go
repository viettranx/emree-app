package hardware

import (
	"io/fs"
	"unsafe"

	"golang.org/x/sys/windows"
)

var systemTimes = kernel32.NewProc("GetSystemTimes")

func readTicks(fs.FS) (ticks, error) {
	var idle, kernel, user windows.Filetime // the time of the kernel includes the idle time
	if ok, _, err := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok == 0 {
		return ticks{}, err
	}
	count := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	total := count(kernel) + count(user)
	return ticks{busy: total - min(count(idle), total), total: total}, nil
}

// Only the maker's driver knows the load of a card, and a driver is never asked inside the app.
func readGPULoad(fs.FS) int { return -1 }
