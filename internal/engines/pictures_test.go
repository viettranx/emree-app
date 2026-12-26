package engines

import (
	"encoding/json"
	"net/netip"
	"runtime"
	"slices"
	"testing"

	"localai/internal/llm"
)

func TestAPictureTravelsInsideTheRequest(t *testing.T) {
	got, err := json.Marshal(turns([]llm.Message{{Role: "system", Content: "a"}, {Role: "user", Content: "b", Pictures: [][]byte{{1, 2, 3}}}}))
	want := `[{"role":"system","content":"a"},{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,AQID"}},{"type":"text","text":"b"}]}]`
	if err != nil || string(got) != want {
		t.Fatal(string(got), err)
	}
}

func TestThePicturePartIsOpenedOnlyWhenAskedFor(t *testing.T) {
	addr := netip.MustParseAddrPort("127.0.0.1:1")
	args := func(l Launch, layers int) []string { return arguments(l, step{8192, layers, 0}, addr) }
	if slices.Contains(args(Launch{File: "/m"}, AllLayers), "--mmproj") {
		t.Fatal("opened without being asked for")
	}
	if a := args(Launch{File: "/m", Vision: "/v"}, AllLayers); !slices.Contains(a, "/v") || !slices.Contains(a, "--ubatch-size") || slices.Contains(a, "--no-mmproj-offload") {
		t.Fatal(a)
	}
	if a := args(Launch{File: "/m", Vision: "/v", VisionOnCPU: true}, AllLayers); !slices.Contains(a, "--no-mmproj-offload") {
		t.Fatal(a)
	}
	if a := args(Launch{File: "/m", Vision: "/v"}, 0); !slices.Contains(a, "--no-mmproj-offload") {
		t.Fatal(a) // the engine fell back to the processor
	}
}

func TestWorkWithSoundWaitsForAModelThatWasOpenedWithoutIt(t *testing.T) {
	plain := Launch{Model: "m", File: "/m"}
	full := Launch{Model: "m", File: "/m", Vision: "/v"}
	m := New(Config{})
	e := newEngine(m, plain)
	e.holders = 1
	m.engines = []*engine{e}
	if use, victim := m.pick(full); use != nil || victim != nil {
		t.Fatal("it has to wait", use, victim)
	}
	e.holders = 0
	if use, victim := m.pick(full); use != nil || victim != e {
		t.Fatal("it has to be opened again", use, victim)
	}
}

func TestTheReaderRunsOnTheCardOrNotAtAll(t *testing.T) {
	l := Launch{File: "/m", Vision: "/v", Window: 16 << 10, Layers: AllLayers, Reader: true}
	if s := steps(l); len(s) != 1 || s[0] != (step{16 << 10, AllLayers, 0}) {
		t.Fatal(s)
	}
	if a := arguments(l, steps(l)[0], netip.MustParseAddrPort("127.0.0.1:1")); !slices.Contains(a, "--special") || slices.Contains(a, "--image-min-tokens") {
		t.Fatal(a)
	}
}

func TestWindowsDoesNotKeepTheFileOfAModelOnTheCardInMemory(t *testing.T) {
	addr := netip.MustParseAddrPort("127.0.0.1:1")
	if a := arguments(Launch{File: "/m"}, step{8192, AllLayers, 0}, addr); slices.Contains(a, "--load-mode") != (runtime.GOOS == "windows") {
		t.Fatal(a)
	}
	if a := arguments(Launch{File: "/m"}, step{8192, 0, 0}, addr); slices.Contains(a, "--load-mode") {
		t.Fatal(a) // on the processor a mapped file can be given back under pressure
	}
}

func TestTheTableIsReadFromTheDisk(t *testing.T) {
	addr := netip.MustParseAddrPort("127.0.0.1:1")
	a := arguments(Launch{File: "/m", Table: "/a,b/t.gguf"}, step{8192, AllLayers, 0}, addr)
	if i := slices.Index(a, "--shard"); i < 0 || a[i+1] != `"/a,b/t.gguf"` || a[i+2] != "--lazy-mode" || a[i+3] != "on" {
		t.Fatal(a)
	}
	if a := arguments(Launch{File: "/m"}, step{8192, AllLayers, 0}, addr); slices.Contains(a, "--shard") {
		t.Fatal(a)
	}
}

func TestExpertsLeaveTheCardBeforeTheWindowGetsSmaller(t *testing.T) {
	l := Launch{File: "/m", Window: 16 << 10, Layers: AllLayers, Experts: 11, MaxExperts: 30}
	want := []step{{16 << 10, AllLayers, 11}, {16 << 10, AllLayers, 17}, {16 << 10, AllLayers, 30}, {8 << 10, AllLayers, 30}, {8 << 10, 0, 0}}
	if got := steps(l); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	addr := netip.MustParseAddrPort("127.0.0.1:1")
	if a := arguments(l, want[0], addr); a[slices.Index(a, "--n-cpu-moe")+1] != "11" {
		t.Fatal(a)
	}
	if a := arguments(l, want[4], addr); slices.Contains(a, "--n-cpu-moe") {
		t.Fatal(a)
	}
}
