package hardware

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	memoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
	processors   = kernel32.NewProc("GetLogicalProcessorInformationEx")
)

func systemParts(Options) []part {
	return []part{{PartOS, readOS}, {PartCPU, readCPU}, {PartRAM, readRAM}, {PartGPU, readDXGI}, {PartGPUDriver, readNVML}}
}

func readOS() (func(*Profile), error) {
	v := windows.RtlGetVersion()
	version := fmt.Sprint(v.MajorVersion)
	if v.MajorVersion == 10 && v.BuildNumber >= 22000 {
		version = "11" // Windows 11 still calls itself 10
	}
	var process, native uint16
	err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native)
	return func(p *Profile) {
		p.OS.Name, p.OS.Version, p.OS.Build = "Windows", version, fmt.Sprint(v.BuildNumber)
		if err == nil && native == 0xaa64 { // IMAGE_FILE_MACHINE_ARM64
			p.Arch = "arm64"
		}
	}, nil
}

func readCPU() (func(*Profile), error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	name, _, err := key.GetStringValue("ProcessorNameString")
	if err != nil {
		return nil, err
	}
	const onlyCores = 0 // RelationProcessorCore
	var size uint32
	_, _, _ = processors.Call(onlyCores, 0, uintptr(unsafe.Pointer(&size))) // fails on purpose and tells the size
	if size == 0 {
		return nil, errors.New("no list of processor cores")
	}
	buf := make([]byte, size)
	if ok, _, err := processors.Call(onlyCores, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return nil, err
	}
	cores := countRecords(buf[:min(int(size), len(buf))])
	threads := windows.GetActiveProcessorCount(windows.ALL_PROCESSOR_GROUPS)
	return func(p *Profile) { p.CPU = CPU{plainSpaces(name), cores, int(threads)} }, nil
}

func readRAM() (func(*Profile), error) {
	// MEMORYSTATUSEX
	var st struct {
		length, load     uint32
		total, available uint64
		_                [5]uint64 // page file and address space
	}
	st.length = uint32(unsafe.Sizeof(st))
	if ok, _, err := memoryStatus.Call(uintptr(unsafe.Pointer(&st))); ok == 0 {
		return nil, err
	}
	return func(p *Profile) { p.RAM = Memory{int64(st.total), int64(st.available)} }, nil
}
