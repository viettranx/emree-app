package hardware

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

const gib = 1 << 30

func TestThisMachine(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("needs the root folder from the caller")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	start := time.Now()
	p := Probe(ctx, Options{Folder: t.TempDir()})
	b, err := json.MarshalIndent(p, "", "  ")
	t.Logf("%s in %s", b, time.Since(start))
	if err != nil || len(p.Unknown) > 0 || p.OS.Version == "" || p.CPU.Cores == 0 || p.CPU.Threads < p.CPU.Cores || p.RAM.Free <= 0 || p.RAM.Free > p.RAM.Total || p.DiskFree <= 0 {
		t.Error("the profile is not complete", err)
	}
	var back Profile
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	back.ProbedAt = p.ProbedAt // the clock of this process does not travel
	if !reflect.DeepEqual(p, back) {
		t.Error("the profile changes on its way through JSON")
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		if m, unified := p.ModelMemory(); !unified || m.Total <= 0 || m.Total > p.RAM.Total || p.GPUs[0].Estimated {
			t.Error("no limit from Metal", m)
		}
	}
}

func TestPartsThatFailAreListed(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	p := collect(ctx, []part{
		{PartGPU, func() (func(*Profile), error) { <-release; return nil, nil }},
		{PartRAM, func() (func(*Profile), error) { return nil, errors.New("broken") }},
		{PartGPUDriver, func() (func(*Profile), error) { panic("driver") }},
		{PartOS, func() (func(*Profile), error) { return nil, errUnsupported }},
		{PartCPU, func() (func(*Profile), error) { return func(p *Profile) { p.CPU.Cores = 4 }, nil }},
	})
	want := []Missing{{PartGPU, Timeout, ""}, {PartRAM, Failed, "broken"}, {PartGPUDriver, Failed, "panic: driver"}, {PartOS, Unsupported, ""}}
	if !reflect.DeepEqual(p.Unknown, want) || p.CPU.Cores != 4 {
		t.Errorf("%+v", p)
	}
}

func laptop() Profile {
	p := Profile{RAM: Memory{16 * gib, 9 * gib}, GPUs: []GPU{
		{ID: "8086-46a6", Vendor: Intel, Name: "Intel(R) Iris(R) Xe Graphics", Kind: Integrated, Memory: Memory{Total: gib / 8}, Estimated: true},
		{ID: "10de-28e0", Vendor: NVIDIA, Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Kind: Discrete, Memory: Memory{8 * gib, 7 * gib}, Estimated: true},
		{ID: "10de-28e0", Vendor: NVIDIA, Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Kind: Discrete, Memory: Memory{8 * gib, 6 * gib}, Driver: "581.57"},
	}}
	finishGPUs(&p)
	return WithOverride(p, Override{})
}

func TestChoiceOfCard(t *testing.T) {
	p := laptop()
	if len(p.GPUs) != 2 || p.GPU != "10de-28e0-0" || p.GPUChoice != ChosenByApp || p.GPUs[1].Driver != "581.57" {
		t.Fatalf("%+v", p)
	}
	if m, unified := p.ModelMemory(); m != (Memory{8 * gib, 6 * gib}) || unified {
		t.Error(m, unified)
	}
	for _, c := range []struct {
		o       Override
		gpu     string
		choice  Choice
		memory  int64
		unknown int
	}{
		{Override{GPU: "8086-46a6-0"}, "8086-46a6-0", ChosenByPerson, 0, 0},
		{Override{GPU: NoGPU}, "", ChosenByPerson, 0, 0},
		{Override{GPU: "1002-7480-0"}, "10de-28e0-0", ChosenByApp, 8 * gib, 1},
		{Override{GPUMemory: 6 * gib}, "10de-28e0-0", ChosenByApp, 6 * gib, 0},
	} {
		got := WithOverride(p, c.o)
		if m, _ := got.ModelMemory(); got.GPU != c.gpu || got.GPUChoice != c.choice || m.Total != c.memory || len(got.Unknown) != c.unknown || got.Override != c.o {
			t.Errorf("%+v: %+v", c.o, got)
		}
	}
	if p.GPUs[1].Memory.Total != 8*gib {
		t.Error("the profile handed in was changed")
	}
}

func TestEngineHasTheLastWord(t *testing.T) {
	p := WithEngineDevices(laptop(), []EngineDevice{
		{"Vulkan0", "vulkan", "NVIDIA GeForce RTX 4060 Laptop GPU", Memory{8 * gib, 5 * gib}},
		{"CUDA0", "cuda", "NVIDIA GeForce RTX 4060 Laptop GPU", Memory{8 * gib, 5 * gib}},
		{"Vulkan1", "vulkan", "AMD Radeon RX 7600", Memory{16 * gib, 15 * gib}},
	})
	if len(p.GPUs) != 3 || !p.GPUs[0].Unusable || len(p.GPUs[1].Engine) != 2 || p.GPUs[1].Memory.Free != 6*gib || p.GPU != "engine-Vulkan1" || p.EngineDevice() != "Vulkan1" || p.GPUs[2].Vendor != AMD {
		t.Errorf("%+v", p)
	}
	if got := WithOverride(p, Override{GPU: "10de-28e0-0"}).EngineDevice(); got != "CUDA0" {
		t.Error("not the fastest way to use the card:", got)
	}
	if p = WithEngineDevices(p, nil); p.GPU != "" || p.EngineDevice() != "" {
		t.Error("a card the engine does not list was chosen:", p.GPU)
	}
}

func TestBorrowedMemoryIsNotTheCardsOwn(t *testing.T) {
	// Measured on a Ryzen AI Max+ 395 with 128 GB, 64 of them set aside for graphics. The engine adds the RAM that the graphics may borrow.
	const mib = int64(1) << 20
	p := Profile{RAM: Memory{64 * gib, 55 * gib}, GPUs: []GPU{{ID: "a", Vendor: AMD, Name: "AMD Radeon(TM) 8060S Graphics", Kind: Discrete, Memory: Memory{Total: 65360 * mib}, Estimated: true}}}
	p = WithEngineDevices(p, []EngineDevice{{"Vulkan0", "vulkan", "AMD Radeon(TM) 8060S Graphics", Memory{98123 * mib, 93217 * mib}}})
	if m, unified := p.ModelMemory(); unified || m.Total != 65360*mib || m.Free != 65360*mib {
		t.Error(m, unified)
	}
}

func TestSharedMemoryOfRTXSpark(t *testing.T) {
	// Measured on an RTX Spark N1X with 128 GB under Windows. NVIDIA's library tells the 8 GB set aside, Windows and CUDA what a model can have.
	const mib, name = int64(1) << 20, "NVIDIA RTX Spark N1X (6144-core Blackwell RTX GPU)"
	const limit = 109503515852
	ram := Memory{127166959616, 101 * gib}
	windows := GPU{ID: "10de-2e13", Vendor: NVIDIA, Name: name, Kind: Unified, Memory: Memory{Total: 8178 * mib}, Limit: limit, Estimated: true}
	library := GPU{ID: "10de-2e13", Vendor: NVIDIA, Name: name, Kind: Discrete, Memory: Memory{8192 * mib, 7065 * mib}, Driver: "617.67"}
	for _, gpus := range [][]GPU{{windows, library}, {windows}} { // the library does not load in every process
		p := Profile{RAM: ram, GPUs: slices.Clone(gpus)}
		finishGPUs(&p)
		p = WithOverride(p, Override{})
		if m, unified := p.ModelMemory(); len(p.GPUs) != 1 || !unified || m != (Memory{limit, 101 * gib}) || p.GPUs[0].Driver != gpus[len(gpus)-1].Driver {
			t.Errorf("%+v", p)
		}
		for _, list := range [][]EngineDevice{
			{{"CUDA0", "cuda", name, Memory{104430 * mib, 104230 * mib}}, {"Vulkan0", "vulkan", name, Memory{8178 * mib, 8178 * mib}}},
			{{"Vulkan0", "vulkan", name, Memory{8178 * mib, 8178 * mib}}, {"CUDA0", "cuda", name, Memory{104430 * mib, 104230 * mib}}},
		} {
			got := WithEngineDevices(p, list)
			if m, unified := got.ModelMemory(); !unified || m.Total != 104430*mib || got.GPUs[0].Estimated || got.EngineDevice() != "CUDA0" {
				t.Errorf("%+v", got)
			}
		}
	}
}

func TestMacWithoutMetalIsMarkedAsEstimated(t *testing.T) {
	p := Profile{RAM: Memory{16 * gib, 6 * gib}, GPUs: []GPU{{ID: "metal-apple-m2", Vendor: Apple, Name: "Apple M2", Kind: Unified}}}
	finishGPUs(&p)
	p = WithOverride(p, Override{})
	m, unified := p.ModelMemory()
	if !p.GPUs[0].Estimated || !unified || m.Total != 16*gib*65/100 || m.Free != 6*gib {
		t.Error(m, unified)
	}
}

func TestKindOfCard(t *testing.T) {
	for _, c := range []struct {
		vendor, name string
		own          int64
		want         Kind
	}{
		{NVIDIA, "", 0, Discrete},
		{AMD, "AMD Radeon RX 7600", 8 * gib, Discrete},
		{AMD, "AMD Radeon 780M Graphics", 4 * gib, Integrated},
		{AMD, "AMD Radeon 780M Graphics", 16 * gib, Integrated},
		{AMD, "AMD Radeon 8060S Graphics", 64 * gib, Discrete},
		{AMD, "AMD Radeon(TM) 8050S Graphics", 32 * gib, Discrete},
		{AMD, "AMD Radeon 8060S Graphics", gib / 2, Integrated},
		{Intel, "Intel(R) Arc(TM) A770 Graphics", 16 * gib, Discrete},
		{Intel, "Intel(R) UHD Graphics", gib / 8, Integrated},
	} {
		if got := kindOf(c.vendor, c.name, c.own); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}

func TestWindowsValues(t *testing.T) {
	nvidia := uint64(32)<<48 | 15<<16 | 8157
	amd := uint64(32)<<48 | 21001<<16 | 9024
	if a, b, c := driverVersion(NVIDIA, nvidia), driverVersion(AMD, amd), driverVersion(AMD, 0); a != "581.57" || b != "32.0.21001.9024" || c != "" {
		t.Error(a, b, c)
	}
	// Two records of 12 and 8 bytes, then one that claims more than there is.
	buf := []byte{0, 0, 0, 0, 12, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 99, 0, 0, 0}
	if n := countRecords(buf); n != 2 {
		t.Error(n)
	}
}

func TestLinuxFiles(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	root := fstest.MapFS{
		"etc/os-release": file("PRETTY_NAME=\"Ubuntu 24.04.3 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\n"),
		"proc/cpuinfo": file("processor\t: 0\nmodel name\t: AMD Ryzen 5 7600\nphysical id\t: 0\ncore id\t\t: 0\n\n" +
			"processor\t: 1\nmodel name\t: AMD Ryzen 5 7600\nphysical id\t: 0\ncore id\t\t: 0\n\n"),
		"proc/meminfo":                                         file("MemTotal:       32768 kB\nMemFree:         1024 kB\nMemAvailable:   16384 kB\n"),
		"sys/bus/pci/devices/0000:00:1f.0/class":               file("0x060100\n"),
		"sys/bus/pci/devices/0000:00:1f.0/vendor":              file("0x8086\n"),
		"sys/bus/pci/devices/0000:01:00.0/class":               file("0x030000\n"),
		"sys/bus/pci/devices/0000:01:00.0/vendor":              file("0x1002\n"),
		"sys/bus/pci/devices/0000:01:00.0/device":              file("0x7480\n"),
		"sys/bus/pci/devices/0000:01:00.0/mem_info_vram_total": file("8573157376\n"),
		"sys/bus/pci/devices/0000:01:00.0/mem_info_vram_used":  file("573157376\n"),
		"sys/bus/pci/devices/0000:02:00.0/class":               file("0x030000\n"),
		"sys/bus/pci/devices/0000:02:00.0/vendor":              file("0x10de\n"),
		"sys/bus/pci/devices/0000:02:00.0/device":              file("0x2882\n"),
	}
	p := collect(t.Context(), linuxParts(root))
	want := []GPU{
		{ID: "1002-7480", Vendor: AMD, Kind: Discrete, Memory: Memory{8573157376, 8000000000}},
		{ID: "10de-2882", Vendor: NVIDIA, Kind: Discrete, Estimated: true},
	}
	if len(p.Unknown) > 0 || p.OS.Name != "Ubuntu" || p.OS.Version != "24.04" || p.CPU != (CPU{"AMD Ryzen 5 7600", 1, 2}) || p.RAM != (Memory{32 << 20, 16 << 20}) || !reflect.DeepEqual(p.GPUs, want) {
		t.Errorf("%+v", p)
	}
	// With its driver the card has a name; without one it was still found above.
	root["proc/driver/nvidia/gpus/0000:02:00.0/information"] = file("Model: \t\t NVIDIA GeForce RTX 4060\nIRQ:   \t\t 204\n")
	root["sys/module/nvidia/version"] = file("620.73.04\n")
	if g := collect(t.Context(), linuxParts(root)).GPUs[1]; g.Name != "NVIDIA GeForce RTX 4060" || g.Driver != "620.73.04" || g.ID != "10de-2882" {
		t.Errorf("%+v", g)
	}
	if p := collect(t.Context(), linuxParts(nil)); len(p.Unknown) != 4 || p.Unknown[0].Reason != Unsupported {
		t.Errorf("%+v", p.Unknown)
	}
}
