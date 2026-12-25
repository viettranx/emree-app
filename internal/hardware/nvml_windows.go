package hardware

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Loaded from the system folder only, where the driver puts it: a file with this name elsewhere may be anything.
var nvml = windows.NewLazySystemDLL("nvml.dll")

// nvmlCall runs a function of the library; every one returns 0 when it worked.
//
//go:uintptrescapes
func nvmlCall(name string, args ...uintptr) error {
	f := nvml.NewProc(name)
	if err := f.Find(); err != nil {
		return err
	}
	if r, _, _ := f.Call(args...); uint32(r) != 0 {
		return fmt.Errorf("%s: error %d", name, uint32(r))
	}
	return nil
}

// readNVML asks NVIDIA's own library, the only source of a card's true free memory.
func readNVML() (func(*Profile), error) {
	if nvml.Load() != nil {
		return func(*Profile) {}, nil // no NVIDIA driver, which is normal
	}
	if err := nvmlCall("nvmlInit_v2"); err != nil {
		return nil, err
	}
	defer func() { _ = nvmlCall("nvmlShutdown") }()
	var driver [96]byte
	if err := nvmlCall("nvmlSystemGetDriverVersion", uintptr(unsafe.Pointer(&driver[0])), uintptr(len(driver))); err != nil {
		return nil, err
	}
	var count uint32
	if err := nvmlCall("nvmlDeviceGetCount_v2", uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	var out []GPU
	for i := range count {
		g, err := nvmlDevice(i)
		if err != nil {
			return nil, err
		}
		g.Driver = windows.ByteSliceToString(driver[:])
		out = append(out, g)
	}
	return func(p *Profile) { p.GPUs = append(p.GPUs, out...) }, nil
}

func nvmlDevice(i uint32) (GPU, error) {
	var handle uintptr
	if err := nvmlCall("nvmlDeviceGetHandleByIndex_v2", uintptr(i), uintptr(unsafe.Pointer(&handle))); err != nil {
		return GPU{}, err
	}
	var name [96]byte
	if err := nvmlCall("nvmlDeviceGetName", handle, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))); err != nil {
		return GPU{}, err
	}
	var m struct{ total, free, used uint64 } // nvmlMemory_t
	if err := nvmlCall("nvmlDeviceGetMemoryInfo", handle, uintptr(unsafe.Pointer(&m))); err != nil {
		return GPU{}, err
	}
	// nvmlPciInfo_t
	var pci struct {
		_                               [16]byte // the bus address in an old form
		domain, bus, slot, model, maker uint32
		_                               [32]byte // the bus address as text
	}
	if err := nvmlCall("nvmlDeviceGetPciInfo_v3", handle, uintptr(unsafe.Pointer(&pci))); err != nil {
		return GPU{}, err
	}
	return GPU{
		// The model number holds the card in its upper half and NVIDIA in the lower one. DXGI gives the same pair.
		ID: pciID(pci.model&0xffff, pci.model>>16), Vendor: NVIDIA, Name: windows.ByteSliceToString(name[:]),
		Kind: Discrete, Memory: Memory{int64(m.total), int64(m.free)},
	}, nil
}
