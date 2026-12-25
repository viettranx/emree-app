package engines

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// tieChildren puts the supervisor into a job that Windows ends with its last handle. The engine is born inside the job,
// so there is no moment in which it could be left behind. The handle stays open until the supervisor ends.
func tieChildren() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

func noWindow() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func supervisorAttr() *syscall.SysProcAttr { return noWindow() }
func engineAttr() *syscall.SysProcAttr     { return noWindow() }

func stopLeftovers(string) {} // the job leaves none
