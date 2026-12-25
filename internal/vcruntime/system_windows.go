package vcruntime

import (
	"errors"
	"os/exec"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func installed() uint32 {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return 0
	}
	return oldest(dir)
}

// oldest reads the versions of the libraries in a folder.
func oldest(dir string) uint32 {
	low := ^uint32(0)
	for _, name := range []string{"msvcp140.dll", "msvcp140_1.dll", "vcruntime140.dll", "vcruntime140_1.dll"} {
		low = min(low, versionOf(filepath.Join(dir, name)))
	}
	return low
}

func versionOf(file string) uint32 {
	size, err := windows.GetFileVersionInfoSize(file, nil)
	if err != nil || size == 0 {
		return 0
	}
	b := make([]byte, size)
	if windows.GetFileVersionInfo(file, 0, size, unsafe.Pointer(&b[0])) != nil {
		return 0
	}
	var info *windows.VS_FIXEDFILEINFO
	var n uint32
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\`, unsafe.Pointer(&info), &n) != nil || info == nil {
		return 0
	}
	return info.FileVersionMS
}

// install shows Microsoft's own small window with the progress. The installer asks Windows for the right to install by itself.
func install(program string) (int, error) {
	err := exec.Command(program, "/install", "/passive", "/norestart").Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}
