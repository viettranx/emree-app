package storage

import "os"

// NVIDIADriver is the version of the NVIDIA driver that Linux has loaded, like 620.73.04, or nothing.
func NVIDIADriver() string {
	version, _ := os.ReadFile("/sys/module/nvidia/version")
	return string(version)
}
