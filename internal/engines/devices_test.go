package engines

import (
	"os"
	"testing"
)

func TestDeviceList(t *testing.T) {
	list, err := readDevices([]byte("load_backend: loaded CUDA backend\r\nAvailable devices:\r\n  CUDA0: NVIDIA GeForce RTX 4090 (24563 MiB, 22994 MiB free)\r\n  Vulkan0: AMD Radeon(TM) Graphics (RADV) (512 MiB, 400 MiB free)\r\n  BLAS: Accelerate (0 MiB, 0 MiB free)\r\n"))
	if err != nil || len(list) != 2 || list[0].ID != "CUDA0" || list[0].Backend != "cuda" || list[0].Name != "NVIDIA GeForce RTX 4090" || list[0].Memory.Total != 24563<<20 || list[1].Name != "AMD Radeon(TM) Graphics (RADV)" {
		t.Fatalf("%+v %v", list, err)
	}
	if list, err := readDevices([]byte("Available devices:\n  (none)\n")); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err := readDevices([]byte("error: invalid argument")); err == nil {
		t.Fatal("no list was taken for an empty one")
	}
}

func TestTheEngineIsAskedForItsCards(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var d Devices
	if list, ok := d.Of(t.Context(), self, "driver 1"); !ok || len(list) != 1 || list[0].ID != "CUDA0" {
		t.Fatal(list, ok)
	}
	if _, ok := d.Of(t.Context(), self+"-missing", ""); ok {
		t.Fatal("an engine that is not there has answered")
	}
}
