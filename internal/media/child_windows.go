package media

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"localai/internal/files"
	"localai/internal/storage"
)

const maxMemory = 1 << 30 // bytes for the process that decodes

// decode uses Media Foundation, which is part of Windows. Which kinds of files it reads depends on the edition of Windows.
func decode(ctx context.Context, from string, to storage.Scratch, most int64) error {
	if done, err := ready(from, to, most); done || err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	in, err := files.OpenPicked(from)
	if err != nil {
		return err
	}
	ok := known(in)
	_ = in.Close()
	if !ok {
		return ErrFormat
	}
	return apart(ctx, self, []string{"worker", "sound"}, from, to, task{Most: most, Time: maxTime})
}

// hideWindow keeps a black console window from flashing up.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// confine limits this process: Go's own limit does not count the memory of the system's libraries. It cannot start other programs either.
func confine() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	info.BasicLimitInformation.ActiveProcessLimit = 1
	info.ProcessMemoryLimit = maxMemory
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

func pourSystem(path string, to io.Writer) error {
	if err := confine(); err != nil {
		return fmt.Errorf("limits: %w", err)
	}
	runtime.LockOSThread() // COM belongs to a thread; the process ends right after
	return readSource(path, to)
}
