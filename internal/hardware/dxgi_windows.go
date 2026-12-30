package hardware

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	createDXGIFactory1 = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	createD3D12Device  = windows.NewLazySystemDLL("d3d12.dll").NewProc("D3D12CreateDevice")

	iidFactory1 = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidAdapter3 = windows.GUID{Data1: 0x645967a4, Data2: 0x1392, Data3: 0x4310, Data4: [8]byte{0xa7, 0x98, 0x80, 0x53, 0xce, 0x3e, 0x93, 0xfd}}
	iidDevice12 = windows.GUID{Data1: 0x189819f1, Data2: 0x1db6, Data3: 0x4b57, Data4: [8]byte{0xbe, 0x54, 0x18, 0x21, 0x33, 0x9b, 0x85, 0xf7}}
	iidDevice   = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
)

// Places in the method tables of dxgi.h, dxgi1_4.h and d3d12.h, counted from IUnknown.
const (
	queryInterface        = 0
	release               = 2
	checkInterfaceSupport = 9  // IDXGIAdapter
	getDesc1              = 10 // IDXGIAdapter1
	enumAdapters1         = 12 // IDXGIFactory1
	checkFeatureSupport   = 13 // ID3D12Device
	queryVideoMemoryInfo  = 14 // IDXGIAdapter3

	adapterSoftware = 2
)

// comObject is any object of DXGI: a pointer to its method table comes first.
type comObject struct{ methods *[15]uintptr }

// call runs a method and reports whether it succeeded: failures are negative.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(r) >= 0
}

// adapterDesc is DXGI_ADAPTER_DESC1.
type adapterDesc struct {
	description                                                     [128]uint16
	vendor, device, subSys, revision                                uint32
	dedicatedVideoMemory, dedicatedSystemMemory, sharedSystemMemory uintptr
	luid                                                            [2]uint32
	flags                                                           uint32
}

// readDXGI lists the cards Windows knows. Their free memory is only the share Windows grants this process, so it is marked as an estimate.
func readDXGI() (func(*Profile), error) {
	if err := createDXGIFactory1.Find(); err != nil {
		return nil, err
	}
	var factory *comObject
	if r, _, _ := createDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&factory))); int32(r) < 0 || factory == nil {
		return nil, fmt.Errorf("CreateDXGIFactory1: 0x%x", uint32(r))
	}
	defer factory.call(release)
	var out []GPU
	for i := range uintptr(32) { // the call fails after the last card; the bound is for a driver that never says so
		var a *comObject
		if !factory.call(enumAdapters1, i, uintptr(unsafe.Pointer(&a))) || a == nil {
			break
		}
		if g, ok := adapter(a); ok {
			out = append(out, g)
		}
		a.call(release)
	}
	return func(p *Profile) { p.GPUs = append(p.GPUs, out...) }, nil
}

func adapter(a *comObject) (GPU, bool) {
	var d adapterDesc
	if !a.call(getDesc1, uintptr(unsafe.Pointer(&d))) || d.flags&adapterSoftware != 0 {
		return GPU{}, false
	}
	own := int64(d.dedicatedVideoMemory)
	g := GPU{ID: pciID(d.vendor, d.device), Vendor: vendorOf(d.vendor), Name: windows.UTF16ToString(d.description[:]), Memory: Memory{Total: own}, Estimated: true}
	g.Kind = kindOf(g.Vendor, g.Name, own)
	var driver uint64
	if a.call(checkInterfaceSupport, uintptr(unsafe.Pointer(&iidDevice)), uintptr(unsafe.Pointer(&driver))) {
		g.Driver = driverVersion(g.Vendor, driver)
	}
	var a3 *comObject
	if a.call(queryInterface, uintptr(unsafe.Pointer(&iidAdapter3)), uintptr(unsafe.Pointer(&a3))) && a3 != nil {
		defer a3.call(release)
		type info struct{ budget, usage, reservable, reserved uint64 } // DXGI_QUERY_VIDEO_MEMORY_INFO
		var near, far info
		const node, local, nonLocal = 0, 0, 1
		if a3.call(queryVideoMemoryInfo, node, local, uintptr(unsafe.Pointer(&near))) && near.budget > near.usage {
			g.Memory.Free = min(own, int64(near.budget-near.usage))
		}
		if g.Vendor == NVIDIA && sharesMemory(a) {
			// Both segments are the same chips here, and drivers differ in how they divide them.
			a3.call(queryVideoMemoryInfo, node, nonLocal, uintptr(unsafe.Pointer(&far)))
			g.Kind, g.Limit = Unified, int64(near.budget+far.budget)
		}
	}
	return g, true
}

// sharesMemory asks Direct3D whether the processor and this card use the same memory.
func sharesMemory(a *comObject) bool {
	if createD3D12Device.Find() != nil {
		return false
	}
	const level11, architecture = 0xb000, 1 // D3D_FEATURE_LEVEL_11_0, D3D12_FEATURE_ARCHITECTURE
	var device *comObject
	if r, _, _ := createD3D12Device.Call(uintptr(unsafe.Pointer(a)), level11, uintptr(unsafe.Pointer(&iidDevice12)), uintptr(unsafe.Pointer(&device))); int32(r) < 0 || device == nil {
		return false
	}
	defer device.call(release)
	var d struct{ node, tiles, shared, coherent uint32 } // D3D12_FEATURE_DATA_ARCHITECTURE
	return device.call(checkFeatureSupport, architecture, uintptr(unsafe.Pointer(&d)), unsafe.Sizeof(d)) && d.shared != 0
}
