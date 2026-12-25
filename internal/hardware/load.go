package hardware

import (
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Load is how busy the machine is, in percent. -1 means unknown.
type Load struct {
	CPU int `json:"cpu"`
	GPU int `json:"gpu"`
	RAM int `json:"ram"`
}

// ticks counts the time of all processor cores since the machine started.
type ticks struct{ busy, total uint64 }

// Meter reads the load again and again. It only asks the system itself and never a graphics driver, which could hang the app.
type Meter struct {
	system fs.FS // see Options.System

	mu    sync.Mutex
	last  ticks
	at    time.Time
	shown Load
}

// NewMeter returns a meter. system is Options.System.
func NewMeter(system fs.FS) *Meter { return &Meter{system: system} }

const (
	firstLook = 150 * time.Millisecond // the load of a processor is only known over a span of time
	leastSpan = 500 * time.Millisecond
)

// Read returns the load since the call before.
func (m *Meter) Read() Load {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.at.IsZero() {
		m.last, _ = readTicks(m.system)
		time.Sleep(firstLook)
	} else if time.Since(m.at) < leastSpan {
		return m.shown
	}
	now, err := readTicks(m.system)
	m.shown = Load{CPU: -1, GPU: readGPULoad(m.system), RAM: m.ram()}
	if err == nil {
		m.shown.CPU = share(m.last, now)
	}
	m.last, m.at = now, time.Now()
	return m.shown
}

func (m *Meter) ram() int {
	for _, part := range systemParts(Options{System: m.system}) {
		if part.name != PartRAM {
			continue
		}
		var p Profile
		if fill, err := part.read(); err == nil {
			fill(&p)
		}
		if p.RAM.Total > 0 && p.RAM.Free > 0 {
			return percent(uint64(max(0, p.RAM.Total-p.RAM.Free)), uint64(p.RAM.Total))
		}
	}
	return -1
}

func share(before, now ticks) int {
	if now.total <= before.total || now.busy < before.busy {
		return -1
	}
	return percent(now.busy-before.busy, now.total-before.total)
}

func percent(part, whole uint64) int { return int(min(100, (part*100+whole/2)/whole)) }

// procTicks reads the first line of proc/stat: user nice system idle iowait irq softirq steal. No build tag, so that it is tested everywhere.
func procTicks(root fs.FS) (ticks, error) {
	if root == nil {
		return ticks{}, errUnsupported
	}
	b, err := fs.ReadFile(root, "proc/stat")
	if err != nil {
		return ticks{}, err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return ticks{}, errUnsupported
	}
	var t ticks
	for i, f := range fields[1:min(len(fields), 9)] {
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return ticks{}, err
		}
		t.total += n
		if i != 3 && i != 4 { // idle, and waiting for the disk
			t.busy += n
		}
	}
	return t, nil
}

// sysGPULoad is published by the AMD driver only. The busiest card counts.
func sysGPULoad(root fs.FS) int {
	if root == nil {
		return -1
	}
	most := -1
	files, _ := fs.Glob(root, "sys/class/drm/card*/device/gpu_busy_percent")
	for _, file := range files {
		b, err := fs.ReadFile(root, file)
		if n, bad := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && bad == nil && n >= 0 && n <= 100 {
			most = max(most, n)
		}
	}
	return most
}
