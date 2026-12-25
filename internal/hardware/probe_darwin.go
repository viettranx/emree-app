package hardware

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
)

func systemParts(Options) []part {
	return []part{{PartOS, readOS}, {PartCPU, readCPU}, {PartRAM, readRAM}, {PartGPU, readGPUs}}
}

// number reads a figure that the system keeps in 4 or in 8 bytes, which differs from name to name.
func number(name string) (int64, error) {
	b, err := unix.SysctlRaw(name)
	switch {
	case err != nil:
		return 0, fmt.Errorf("%s: %w", name, err)
	case len(b) == 4:
		return int64(binary.LittleEndian.Uint32(b)), nil
	case len(b) == 8:
		return int64(binary.LittleEndian.Uint64(b)), nil
	}
	return 0, fmt.Errorf("%s: %d bytes", name, len(b))
}

func readOS() (func(*Profile), error) {
	version, err := unix.Sysctl("kern.osproductversion")
	build, _ := unix.Sysctl("kern.osversion")
	return func(p *Profile) { p.OS.Name, p.OS.Version, p.OS.Build = "macOS", version, build }, err
}

func readCPU() (func(*Profile), error) {
	name, err := unix.Sysctl("machdep.cpu.brand_string")
	cores, err2 := number("hw.physicalcpu")
	threads, err3 := number("hw.logicalcpu")
	translated, _ := number("sysctl.proc_translated") // missing on Intel Macs
	return func(p *Profile) {
		p.CPU = CPU{name, int(cores), int(threads)}
		if translated == 1 {
			p.Arch = "arm64"
		}
	}, errors.Join(err, err2, err3)
}

func readRAM() (func(*Profile), error) {
	total, err := number("hw.memsize")
	page, freeErr := number("vm.pagesize")
	// What Activity Monitor counts as not used: free pages, and caches that can be dropped at once.
	var free int64
	for _, name := range []string{"vm.page_free_count", "vm.page_purgeable_count", "vm.page_pageable_external_count"} {
		n, err := number(name)
		freeErr = errors.Join(freeErr, err)
		free += n * page
	}
	return func(p *Profile) {
		p.RAM = Memory{total, free}
		if freeErr != nil {
			p.RAM.Free = 0
			p.Unknown = append(p.Unknown, Missing{PartRAM, Failed, freeErr.Error()})
		}
	}, err
}

func readGPUs() (func(*Profile), error) {
	gpus, err := metalGPUs()
	if err == nil {
		return func(p *Profile) { p.GPUs = append(p.GPUs, gpus...) }, nil
	}
	// Every Mac with an Apple processor has its graphics in the same chip, so the card is known even without Metal.
	name, _ := unix.Sysctl("machdep.cpu.brand_string")
	if !strings.HasPrefix(name, "Apple") {
		return nil, err
	}
	return func(p *Profile) {
		p.Unknown = append(p.Unknown, Missing{PartGPUDriver, Failed, err.Error()})
		p.GPUs = append(p.GPUs, GPU{ID: metalID(name), Vendor: Apple, Name: name, Kind: Unified})
	}, nil
}

func metalID(name string) string { return "metal-" + strings.ReplaceAll(plainName(name), " ", "-") }

// metalGPUs asks Metal for its cards and for how much memory it recommends to use at most.
func metalGPUs() ([]GPU, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	var copyAllDevices func() objc.ID
	purego.RegisterLibFunc(&copyAllDevices, lib, "MTLCopyAllDevices")
	list := copyAllDevices()
	if list == 0 {
		return nil, errors.New("no device list from Metal")
	}
	defer list.Send(objc.RegisterName("release"))
	n := objc.Send[uint](list, objc.RegisterName("count"))
	if n == 0 {
		return nil, errors.New("no device in Metal's list")
	}
	var out []GPU
	for i := range n {
		d := objc.Send[objc.ID](list, objc.RegisterName("objectAtIndex:"), i)
		name := objc.Send[string](objc.Send[objc.ID](d, objc.RegisterName("name")), objc.RegisterName("UTF8String"))
		limit := int64(objc.Send[uint64](d, objc.RegisterName("recommendedMaxWorkingSetSize")))
		g := GPU{ID: metalID(name), Vendor: vendorByName(name), Name: name}
		switch {
		case g.Vendor == Apple:
			g.Kind, g.Limit = Unified, limit
		case objc.Send[bool](d, objc.RegisterName("isLowPower")):
			g.Kind, g.Memory.Total, g.Estimated = Integrated, limit, true
		default:
			g.Kind, g.Memory.Total, g.Estimated = Discrete, limit, true
		}
		out = append(out, g)
	}
	return out, nil
}
