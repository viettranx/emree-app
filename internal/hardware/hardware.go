// Package hardware finds out what this machine is: system, processor, memory, graphics cards and disk space.
package hardware

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"localai/internal/storage"
)

// Kind says how a graphics processor gets its memory.
type Kind string

const (
	Discrete   Kind = "discrete"   // memory of its own
	Integrated Kind = "integrated" // borrows from the main memory, usually slow
	Unified    Kind = "unified"    // Apple Silicon and NVIDIA RTX Spark: processor and graphics share all memory
)

// Makers with a name of their own. Any other is OtherVendor.
const (
	NVIDIA      = "nvidia"
	AMD         = "amd"
	Intel       = "intel"
	Apple       = "apple"
	OtherVendor = "other"
)

// Parts of the probe, as they appear in Profile.Unknown.
const (
	PartOS        = "os"
	PartCPU       = "cpu"
	PartRAM       = "ram"
	PartGPU       = "gpu"
	PartGPUDriver = "gpu_driver" // the maker's own library; the cards may still be known without it
	PartDisk      = "disk"
	PartOverride  = "override"
)

// Why a part is unknown.
const (
	Failed      = "failed"
	Timeout     = "timeout"
	Unsupported = "not_supported"
	NotFound    = "not_found"
	Skipped     = "skipped" // it crashed or hung before
)

var (
	errUnsupported = errors.New("not available on this system")
	errSkipped     = errors.New("left out")
)

// Memory is in bytes. Zero means unknown.
type Memory struct {
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
}

// OS is the operating system. System is "darwin", "windows" or "linux"; Name is the one people know.
type OS struct {
	System  string `json:"system"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Build   string `json:"build"`
}

// CPU is the processor.
type CPU struct {
	Name    string `json:"name"`
	Cores   int    `json:"cores"`
	Threads int    `json:"threads"`
}

// GPU is one graphics processor.
type GPU struct {
	// ID stays the same after a restart, so a choice can be remembered. It is not a serial number.
	ID     string `json:"id"`
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	Kind   Kind   `json:"kind"`
	Driver string `json:"driver"`
	Memory Memory `json:"memory"`
	// Limit is how much of a unified memory the system recommends for graphics at most.
	Limit int64 `json:"limit,omitempty"`
	// Estimated is set when Memory or Limit is a guess or a system budget, not a reading of the card.
	Estimated bool `json:"estimated"`
	// Engine holds the names the AI engine gives this card, one for each of its backends.
	Engine []string `json:"engine,omitempty"`
	// Unusable is set when the AI engine was asked and did not list this card.
	Unusable bool `json:"unusable,omitempty"`
}

// Missing is a part of the profile that could not be found out.
type Missing struct {
	Part   string `json:"part"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"` // for the log and the support file
}

// Profile is what is known about this machine.
type Profile struct {
	ProbedAt time.Time `json:"probed_at"`
	OS       OS        `json:"os"`
	Arch     string    `json:"arch"` // of the machine, also when the app itself is translated
	CPU      CPU       `json:"cpu"`
	RAM      Memory    `json:"ram"` // Free counts memory the system can hand out at once, such as file caches
	GPUs     []GPU     `json:"gpus"`
	// GPU is the ID of the card in use, empty when models run on the processor. GPUChoice says who chose it.
	GPU       string    `json:"gpu"`
	GPUChoice Choice    `json:"gpu_choice"`
	DiskFree  int64     `json:"disk_free"`
	Override  Override  `json:"override"`
	Unknown   []Missing `json:"unknown"`
}

// Options says what to look at.
type Options struct {
	// Folder is where models are kept; its disk is measured. Empty skips the disk.
	Folder   string
	Override Override
	// System is the root folder "/", used only on Linux, where the facts are files under proc and sys.
	// The caller hands it in because this package may not open files by path.
	System fs.FS
}

// part reads one thing and returns how to write it into the profile.
type part struct {
	name string
	read func() (func(*Profile), error)
}

// Probe looks at the machine. A part that fails or is not done when ctx ends is listed in Unknown; the rest is still returned.
// Graphics drivers can hang or crash, so the app uses Child instead.
func Probe(ctx context.Context, o Options) Profile { return probe(ctx, o, nil) }

func probe(ctx context.Context, o Options, skip []string) Profile {
	parts := systemParts(o)
	for i := range parts {
		if slices.Contains(skip, parts[i].name) {
			parts[i].read = func() (func(*Profile), error) { return nil, errSkipped }
		}
	}
	if o.Folder != "" {
		parts = append(parts, part{PartDisk, func() (func(*Profile), error) {
			n, err := storage.FreeSpace(o.Folder)
			return func(p *Profile) { p.DiskFree = n }, err
		}})
	}
	p := collect(ctx, parts)
	p.OS.System = runtime.GOOS
	if p.Arch == "" {
		p.Arch = runtime.GOARCH
	}
	finishGPUs(&p)
	return WithOverride(p, o.Override)
}

// collect runs all parts at once, so that one that hangs does not hold up the others.
func collect(ctx context.Context, parts []part) Profile {
	type result struct {
		i    int
		fill func(*Profile)
		err  error
	}
	p := Profile{ProbedAt: time.Now(), GPUs: []GPU{}, Unknown: []Missing{}}
	done := make(chan result, len(parts)) // has room for all, so a late part can still end
	for i, pt := range parts {
		go func() {
			r := result{i: i}
			defer func() {
				if e := recover(); e != nil {
					r.err = fmt.Errorf("panic: %v", e)
				}
				done <- r
			}()
			r.fill, r.err = pt.read()
		}()
	}
	results := make([]*result, len(parts))
wait:
	for range parts {
		select {
		case r := <-done:
			results[r.i] = &r
		case <-ctx.Done():
			break wait
		}
	}
	// In the order of the parts, not of arrival, so that two runs give the same profile.
	for i, r := range results {
		switch {
		case r == nil:
			p.Unknown = append(p.Unknown, Missing{Part: parts[i].name, Reason: Timeout})
		case errors.Is(r.err, errUnsupported):
			p.Unknown = append(p.Unknown, Missing{Part: parts[i].name, Reason: Unsupported})
		case errors.Is(r.err, errSkipped):
			p.Unknown = append(p.Unknown, Missing{Part: parts[i].name, Reason: Skipped})
		case r.err != nil:
			p.Unknown = append(p.Unknown, Missing{parts[i].name, Failed, r.err.Error()})
		default:
			r.fill(&p)
		}
	}
	return p
}

// finishGPUs does what needs more than one part of the profile.
func finishGPUs(p *Profile) {
	// The maker's library reads the card itself, the system only knows a budget: keep the better source for NVIDIA.
	exact := slices.ContainsFunc(p.GPUs, func(g GPU) bool { return g.Vendor == NVIDIA && !g.Estimated })
	shared := map[string]int64{}
	for _, g := range p.GPUs {
		if g.Vendor == NVIDIA && g.Estimated && g.Kind == Unified {
			shared[g.ID] = g.Limit
		}
	}
	p.GPUs = slices.DeleteFunc(p.GPUs, func(g GPU) bool { return exact && g.Vendor == NVIDIA && g.Estimated })
	seen := map[string]int{}
	for i := range p.GPUs {
		g := &p.GPUs[i]
		if limit, ok := shared[g.ID]; ok {
			// Of memory that is shared, NVIDIA's library only tells the few gigabytes Windows sets aside: 8 of 128 GB on an RTX Spark.
			g.Kind, g.Limit, g.Estimated = Unified, limit, true
		}
		// Two equal cards differ only in their place in the list.
		n := seen[g.ID]
		seen[g.ID]++
		g.ID = fmt.Sprintf("%s-%d", g.ID, n)
		if g.Kind != Unified {
			continue
		}
		g.Memory = p.RAM
		if g.Limit == 0 {
			g.Limit, g.Estimated = p.RAM.Total*65/100, true // the share in the engines report, for when the system cannot be asked
		}
	}
}

// ModelMemory is the memory models may use on the chosen card. It is zero when they run on the processor from main memory.
// unified means that the total is the system's own limit for graphics, in memory shared with everything else.
func (p Profile) ModelMemory() (m Memory, unified bool) {
	i := slices.IndexFunc(p.GPUs, func(g GPU) bool { return g.ID == p.GPU })
	if p.GPU == "" || i < 0 {
		return Memory{}, false
	}
	switch g := p.GPUs[i]; g.Kind {
	case Discrete:
		return g.Memory, false
	case Unified:
		// Other apps live in the same memory, so what they hold is not free for a model either.
		return Memory{g.Limit, min(g.Limit, g.Memory.Free)}, true
	}
	return Memory{}, false // an integrated card has no memory of its own
}

// vendorOf reads the maker's number on the PCI bus.
func vendorOf(pci uint32) string {
	switch pci {
	case 0x10de:
		return NVIDIA
	case 0x1002, 0x1022:
		return AMD
	case 0x8086:
		return Intel
	case 0x106b:
		return Apple
	}
	return OtherVendor
}

// pciID names a model of card.
func pciID(vendor, device uint32) string { return fmt.Sprintf("%04x-%04x", vendor, device) }

// ryzenAIMax matches the graphics of the Ryzen AI Max processors, such as "AMD Radeon 8060S Graphics". The S tells them from the slow "780M".
var ryzenAIMax = regexp.MustCompile(`\b\d{4}S Graphics$`)

// kindOf guesses the kind of a card from its own memory, because neither Windows nor Linux says it in a simple way.
func kindOf(vendor, name string, own int64) Kind {
	switch {
	case vendor == NVIDIA:
		return Discrete
	case own < 2<<30:
		return Integrated
	case vendor == AMD && ryzenAIMax.MatchString(name):
		// It sits in the processor too, but is much faster than it, and the memory set aside for it is its own.
		return Discrete
	case vendor == AMD && strings.HasSuffix(name, "Graphics"):
		// AMD processors can set aside many gigabytes for "AMD Radeon 780M Graphics"; its real cards are named "RX 7600".
		return Integrated
	}
	return Discrete
}
