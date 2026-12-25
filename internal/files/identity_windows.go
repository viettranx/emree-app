package files

import (
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

// identity names the folder itself, not its path.
func identity(root *os.Root) (volume, folder string, err error) {
	dir, err := root.Open(".")
	if err != nil {
		return "", "", err
	}
	defer dir.Close()
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(dir.Fd()), &i); err != nil {
		return "", "", err
	}
	return strconv.FormatUint(uint64(i.VolumeSerialNumber), 10), strconv.FormatUint(uint64(i.FileIndexHigh)<<32|uint64(i.FileIndexLow), 10), nil
}
