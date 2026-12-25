package hardware

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"localai/internal/storage"
)

// The test program plays the app. "crash" stands for a graphics driver that ends the process while its part is asked for.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		in, _ := io.ReadAll(os.Stdin)
		_, skip, _ := strings.Cut(string(in), `"skip":`)
		switch os.Args[2] {
		case "crash":
			if !strings.Contains(skip, PartGPUDriver) {
				os.Exit(2)
			}
		case "broken":
			os.Exit(2)
		case "hang":
			time.Sleep(time.Minute)
		}
		if RunChild(strings.NewReader(string(in)), os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func child(t *testing.T, how string) *Child {
	c, err := NewChild()
	if err != nil {
		t.Fatal(err)
	}
	c.Args[1] = how
	return c
}

func skipped(p Profile) (out []string) {
	for _, m := range p.Unknown {
		if m.Reason == Skipped {
			out = append(out, m.Part)
		}
	}
	return out
}

func TestAChildFindsTheSame(t *testing.T) {
	here, there := Probe(t.Context(), Options{System: storage.MachineFacts()}), child(t, "hardware").Probe(t.Context(), Options{System: storage.MachineFacts()})
	if there.CPU != here.CPU || there.RAM.Total != here.RAM.Total || there.GPU != here.GPU || len(skipped(there)) != 0 {
		t.Errorf("%+v\n%+v", here, there)
	}
}

func TestACrashInADriverCostsOnlyThatPart(t *testing.T) {
	c := child(t, "crash")
	p := c.Probe(t.Context(), Options{System: storage.MachineFacts()})
	if p.RAM.Total == 0 || !slices.Equal(c.skip, []string{PartGPUDriver}) {
		t.Errorf("%v %+v", c.skip, p)
	}
	c = child(t, "broken")
	if p := c.Probe(t.Context(), Options{System: storage.MachineFacts()}); p.RAM.Total == 0 || len(p.GPUs) != 0 || !slices.Equal(c.skip, risky) {
		t.Errorf("%v %+v", c.skip, p)
	}
}

func TestAHangEndsInTime(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	start := time.Now()
	child(t, "hang").Probe(ctx, Options{System: storage.MachineFacts()})
	if took := time.Since(start); took > 3*time.Second {
		t.Error("took", took)
	}
}
