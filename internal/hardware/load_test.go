package hardware

import (
	"testing"
	"testing/fstest"
)

func TestLoadFromKernelFiles(t *testing.T) {
	root := fstest.MapFS{
		"proc/stat": {Data: []byte("cpu  100 0 50 800 50 0 0 0 9 9\ncpu0 1 1 1 1\n")},
		"sys/class/drm/card0/device/gpu_busy_percent": {Data: []byte("7\n")},
		"sys/class/drm/card1/device/gpu_busy_percent": {Data: []byte("63\n")},
	}
	got, err := procTicks(root)
	if err != nil || got != (ticks{busy: 150, total: 1000}) {
		t.Fatal(got, err)
	}
	if n := share(got, ticks{busy: 200, total: 1200}); n != 25 {
		t.Error(n)
	}
	if n := share(got, got); n != -1 {
		t.Error("no time has passed:", n)
	}
	if n := sysGPULoad(root); n != 63 {
		t.Error(n)
	}
	if n := sysGPULoad(fstest.MapFS{}); n != -1 {
		t.Error(n)
	}
}

func TestMeterOnThisMachine(t *testing.T) {
	got := NewMeter(nil).Read()
	for name, n := range map[string]int{"cpu": got.CPU, "gpu": got.GPU, "ram": got.RAM} {
		if n < -1 || n > 100 {
			t.Error(name, n)
		}
	}
	t.Logf("%+v", got)
}
