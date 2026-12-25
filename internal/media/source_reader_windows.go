package media

import (
	"errors"
	"fmt"
	"io"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This file calls the Source Reader of Media Foundation. The numbers of the functions are their places in the interfaces of mfobjects.h and mfreadwrite.h.

const (
	fnRelease = 2

	// IMFAttributes, which IMFMediaType and IMFSample begin with
	fnGetUINT32 = 7
	fnGetGUID   = 10
	fnSetUINT32 = 21
	fnSetGUID   = 24

	fnContiguous = 41 // IMFSample
	fnLock       = 3  // IMFMediaBuffer
	fnUnlock     = 4

	// IMFSourceReader
	fnSetStreamSelection  = 4
	fnGetCurrentMediaType = 6
	fnSetCurrentMediaType = 7
	fnReadSample          = 9

	mfVersion  = 0x00020070
	mfNoSocket = 1 // MFSTARTUP_NOSOCKET: without the network

	allStreams = 0xfffffffe
	firstAudio = 0xfffffffd

	readError   = 0x01
	readEnd     = 0x02
	readRetyped = 0x20 // the form of the samples is another one from here on

	maxBuffer = 64 << 20
)

var (
	mfplat      = windows.NewLazySystemDLL("mfplat.dll")
	mfreadwrite = windows.NewLazySystemDLL("mfreadwrite.dll")

	procStartup   = mfplat.NewProc("MFStartup")
	procShutdown  = mfplat.NewProc("MFShutdown")
	procMediaType = mfplat.NewProc("MFCreateMediaType")
	procReader    = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")

	mtMajor      = windows.GUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mtSubtype    = windows.GUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mtChannels   = windows.GUID{Data1: 0x37e48bf5, Data2: 0x645e, Data3: 0x4c5b, Data4: [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}
	mtRate       = windows.GUID{Data1: 0x5faeeae7, Data2: 0x0290, Data3: 0x4c31, Data4: [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}
	mtBytesASec  = windows.GUID{Data1: 0x1aab75c8, Data2: 0xcfef, Data3: 0x451c, Data4: [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}
	mtBlock      = windows.GUID{Data1: 0x322de230, Data2: 0x9eeb, Data3: 0x43bd, Data4: [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}
	mtBits       = windows.GUID{Data1: 0xf2deb57f, Data2: 0x40fa, Data3: 0x4764, Data4: [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}
	majorAudio   = windows.GUID{Data1: 0x73647561, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	subtypePCM   = windows.GUID{Data1: 0x00000001, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	numbersOfPCM = []struct {
		key   *windows.GUID
		value uint32
	}{{&mtChannels, 1}, {&mtRate, Rate}, {&mtBits, 16}, {&mtBlock, 2}, {&mtBytesASec, 2 * Rate}}
)

// object is a COM object. It is not in Go's memory.
type object struct{ table *[64]uintptr }

// call calls a function of the object. The arguments may point to variables of Go: the line below keeps those in their place until it returns.
//
//go:uintptrescapes
func (o *object) call(what string, fn int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.table[fn], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return result(what, hr)
}

func (o *object) release() {
	if o != nil {
		_, _, _ = syscall.SyscallN(o.table[fnRelease], uintptr(unsafe.Pointer(o)))
	}
}

func result(what string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s: 0x%08X", what, uint32(hr))
	}
	return nil
}

func readSource(path string, to io.Writer) error {
	for _, p := range []*windows.LazyProc{procStartup, procShutdown, procMediaType, procReader} {
		if err := p.Find(); err != nil { // some editions of Windows come without Media Foundation
			return err
		}
	}
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	defer windows.CoUninitialize()
	hr, _, _ := syscall.SyscallN(procStartup.Addr(), mfVersion, mfNoSocket)
	if err := result("MFStartup", hr); err != nil {
		return err
	}
	defer func() { _, _, _ = syscall.SyscallN(procShutdown.Addr()) }()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var reader *object
	hr, _, _ = syscall.SyscallN(procReader.Addr(), uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&reader)))
	if err := result("MFCreateSourceReaderFromURL", hr); err != nil {
		return err
	}
	defer reader.release()
	if err := choose(reader); err != nil {
		return err
	}
	for {
		var stream, flags uint32
		var at int64
		var sample *object
		if err := reader.call("ReadSample", fnReadSample, firstAudio, 0, uintptr(unsafe.Pointer(&stream)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&sample))); err != nil {
			return err
		}
		err := error(nil)
		if flags&readError != 0 {
			err = errors.New("ReadSample: the stream is broken")
		} else if flags&readRetyped != 0 {
			err = right(reader)
		}
		if err == nil && sample != nil { // there is none at a hole in the sound
			err = pass(sample, to)
		}
		sample.release()
		if err != nil || flags&readEnd != 0 {
			return err
		}
	}
}

// choose asks for the first sound track in the form of this package. The reader decodes and converts it.
func choose(reader *object) error {
	if err := reader.call("SetStreamSelection, all off", fnSetStreamSelection, allStreams, 0); err != nil {
		return err
	}
	if err := reader.call("SetStreamSelection, sound on", fnSetStreamSelection, firstAudio, 1); err != nil {
		return err
	}
	var form *object
	hr, _, _ := syscall.SyscallN(procMediaType.Addr(), uintptr(unsafe.Pointer(&form)))
	if err := result("MFCreateMediaType", hr); err != nil {
		return err
	}
	defer form.release()
	for _, g := range [][2]*windows.GUID{{&mtMajor, &majorAudio}, {&mtSubtype, &subtypePCM}} {
		if err := form.call("SetGUID", fnSetGUID, uintptr(unsafe.Pointer(g[0])), uintptr(unsafe.Pointer(g[1]))); err != nil {
			return err
		}
	}
	for _, n := range numbersOfPCM {
		if err := form.call("SetUINT32", fnSetUINT32, uintptr(unsafe.Pointer(n.key)), uintptr(n.value)); err != nil {
			return err
		}
	}
	if err := reader.call("SetCurrentMediaType", fnSetCurrentMediaType, firstAudio, 0, uintptr(unsafe.Pointer(form))); err != nil {
		return err
	}
	return right(reader)
}

// right checks what the reader gives now. Samples in another form would be taken for noise.
func right(reader *object) error {
	var form *object
	if err := reader.call("GetCurrentMediaType", fnGetCurrentMediaType, firstAudio, uintptr(unsafe.Pointer(&form))); err != nil {
		return err
	}
	defer form.release()
	var kind windows.GUID
	if err := form.call("GetGUID", fnGetGUID, uintptr(unsafe.Pointer(&mtSubtype)), uintptr(unsafe.Pointer(&kind))); err != nil {
		return err
	}
	if kind != subtypePCM {
		return fmt.Errorf("the samples are %s", kind)
	}
	for _, n := range numbersOfPCM[:3] {
		var v uint32
		if err := form.call("GetUINT32", fnGetUINT32, uintptr(unsafe.Pointer(n.key)), uintptr(unsafe.Pointer(&v))); err != nil {
			return err
		}
		if v != n.value {
			return fmt.Errorf("the samples have %d where %d was asked for", v, n.value)
		}
	}
	return nil
}

func pass(sample *object, to io.Writer) error {
	var buffer *object
	if err := sample.call("ConvertToContiguousBuffer", fnContiguous, uintptr(unsafe.Pointer(&buffer))); err != nil {
		return err
	}
	defer buffer.release()
	var data *byte
	var most, size uint32
	if err := buffer.call("Lock", fnLock, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&most)), uintptr(unsafe.Pointer(&size))); err != nil {
		return err
	}
	defer func() { _ = buffer.call("Unlock", fnUnlock) }()
	if size == 0 {
		return nil
	}
	if data == nil || size > most || size > maxBuffer {
		return errors.New("Lock: odd size")
	}
	_, err := to.Write(unsafe.Slice(data, size))
	return err
}
