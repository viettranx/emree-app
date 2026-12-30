package engines

import (
	"bytes"
	"context"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"localai/internal/hardware"
)

const (
	listTime  = 30 * time.Second // the first start may be held up by a virus scanner that reads the libraries
	listWait  = 3 * time.Second  // how long a question waits for it
	maxOutput = 64 << 10
)

// Devices remembers which graphics cards an engine can use. The engine has the last word on that: with a library missing it still runs,
// only without the card and many times slower.
type Devices struct {
	mu    sync.Mutex
	key   string
	asked chan struct{} // closed when the answer is there
	list  []hardware.EngineDevice
	ok    bool
}

// Of returns the cards an engine lists. It is false while the engine has not answered, or when it could not be asked.
// drivers changes when the cards or their drivers do; the engine is then asked again.
func (d *Devices) Of(ctx context.Context, binary, drivers string) ([]hardware.EngineDevice, bool) {
	st, err := os.Stat(binary)
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	key := strings.Join([]string{binary, st.ModTime().String(), strconv.FormatInt(st.Size(), 10), drivers}, "|")
	d.mu.Lock()
	if d.key != key {
		asked := make(chan struct{})
		d.key, d.asked, d.list, d.ok = key, asked, nil, false
		go func() {
			defer close(asked)
			list, err := listDevices(binary)
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.key == key {
				d.list, d.ok = list, err == nil
			}
		}()
	}
	asked := d.asked
	d.mu.Unlock()
	select {
	case <-asked:
	case <-time.After(listWait):
	case <-ctx.Done():
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.list, d.ok && d.key == key
}

// IsCUDA tells an NVIDIA card that is used in its own way.
func IsCUDA(d hardware.EngineDevice) bool { return d.Backend == "cuda" }

// CheckCUDA says whether an engine sees an NVIDIA card through CUDA.
func CheckCUDA(ctx context.Context, binary string) error {
	list, err := listDevices(binary)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, IsCUDA) {
		return ErrUnfit
	}
	return ctx.Err()
}

func listDevices(binary string) ([]hardware.EngineDevice, error) {
	out := &head{}
	p, err := startProcess(binary, append(append([]string{}, tag...), "--list-devices"), environment("", ""), out)
	if err != nil {
		return nil, err
	}
	select {
	case <-p.done:
	case <-time.After(listTime):
		p.stop()
		return nil, context.DeadlineExceeded
	}
	return readDevices(out.b)
}

// A line looks like "  CUDA0: NVIDIA GeForce RTX 4090 (24563 MiB, 22994 MiB free)".
var deviceLine = regexp.MustCompile(`^\s+(([A-Za-z]+)\d*): (.+) \((\d+) MiB, (\d+) MiB free\)\s*$`)

func readDevices(out []byte) ([]hardware.EngineDevice, error) {
	_, rest, found := bytes.Cut(out, []byte("Available devices:"))
	if !found {
		return nil, io.ErrUnexpectedEOF
	}
	list := []hardware.EngineDevice{}
	for line := range strings.Lines(string(rest)) {
		m := deviceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		total, _ := strconv.ParseInt(m[4], 10, 64)
		free, _ := strconv.ParseInt(m[5], 10, 64)
		if total == 0 {
			continue // a library for the processor, such as Accelerate on a Mac
		}
		list = append(list, hardware.EngineDevice{ID: m[1], Backend: strings.ToLower(m[2]), Name: m[3], Memory: hardware.Memory{Total: total << 20, Free: free << 20}})
	}
	return list, nil
}

// head keeps the beginning of what a program prints.
type head struct {
	mu sync.Mutex
	b  []byte
}

func (h *head) Write(b []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.b = append(h.b, b[:min(len(b), maxOutput-len(h.b))]...)
	return len(b), nil
}
