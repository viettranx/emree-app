package engines

import (
	"os/exec"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// keyFile is where Basalt reads its key. Windows has no name for the input of a program, so it is a pipe that can be read once. name is random.
func keyFile(name string) string { return `\\.\pipe\localai-` + name }

// hand gives the engine its key before it starts: it opens the pipe that the command line names. Only this person can read it.
func hand(c *exec.Cmd, key string) error {
	i := slices.Index(c.Args, keyOption)
	if i < 0 || i+1 >= len(c.Args) {
		return windows.ERROR_INVALID_PARAMETER
	}
	path, err := windows.UTF16PtrFromString(c.Args[i+1])
	if err != nil {
		return err
	}
	who, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;OW)")
	if err != nil {
		return err
	}
	access := windows.SecurityAttributes{SecurityDescriptor: who}
	access.Length = uint32(unsafe.Sizeof(access))
	pipe, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_OUTBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 0, 0, &access)
	if err != nil {
		return err
	}
	go func() {
		defer windows.CloseHandle(pipe)
		if err := windows.ConnectNamedPipe(pipe, nil); err != nil && err != windows.ERROR_PIPE_CONNECTED {
			return
		}
		var n uint32
		if windows.WriteFile(pipe, []byte(key+"\n"), &n, nil) == nil {
			_ = windows.FlushFileBuffers(pipe) // waits until it was read
		}
	}()
	return nil
}
