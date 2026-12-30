package hardware

import (
	"cmp"
	"slices"
	"strings"
)

// Choice says who chose the graphics card in use.
type Choice string

const (
	ChosenByApp    Choice = "auto"
	ChosenByPerson Choice = "manual"
)

// NoGPU as Override.GPU makes models run on the processor.
const NoGPU = "none"

// Override is what the person corrected. Empty fields leave the finding as it is.
type Override struct {
	GPU       string `json:"gpu,omitempty"`        // ID of a card, or NoGPU
	GPUMemory int64  `json:"gpu_memory,omitempty"` // for the card in use: its total, or the limit of a unified memory
}

// WithOverride applies the person's corrections to a fresh profile and chooses the card.
// The profile keeps the corrections, so that they stay visible. To take one back, probe again.
func WithOverride(p Profile, o Override) Profile {
	p.GPUs, p.Unknown = slices.Clone(p.GPUs), slices.Clone(p.Unknown)
	p.Override = o
	p.Unknown = slices.DeleteFunc(p.Unknown, func(m Missing) bool { return m.Part == PartOverride })
	p.GPU, p.GPUChoice = best(p.GPUs), ChosenByApp
	switch {
	case o.GPU == "":
	case o.GPU == NoGPU:
		p.GPU, p.GPUChoice = "", ChosenByPerson
	case slices.ContainsFunc(p.GPUs, func(g GPU) bool { return g.ID == o.GPU && !g.Unusable }):
		p.GPU, p.GPUChoice = o.GPU, ChosenByPerson
	default:
		// The card was taken out, or the engine cannot use it. Go on with what is there and say so.
		p.Unknown = append(p.Unknown, Missing{Part: PartOverride, Reason: NotFound, Detail: o.GPU})
	}
	if o.GPUMemory <= 0 {
		return p
	}
	for i := range p.GPUs {
		g := &p.GPUs[i]
		if g.ID != p.GPU {
			continue
		}
		g.Estimated = true
		if g.Kind == Unified {
			g.Limit = o.GPUMemory
		} else {
			g.Memory = Memory{o.GPUMemory, min(g.Memory.Free, o.GPUMemory)}
		}
	}
	return p
}

// best prefers a card with its own memory, then the larger one, then the first.
func best(gpus []GPU) string {
	rank := map[Kind]int{Discrete: 3, Unified: 2, Integrated: 1}
	id, top := "", GPU{}
	for _, g := range gpus {
		if !g.Unusable && (id == "" || cmp.Or(cmp.Compare(rank[g.Kind], rank[top.Kind]), cmp.Compare(g.Memory.Total, top.Memory.Total)) > 0) {
			id, top = g.ID, g
		}
	}
	return id
}

// EngineDevice is one entry of the AI engine's own device list.
type EngineDevice struct {
	ID      string // the engine's name for it
	Backend string // the same card appears once for each backend
	Name    string
	Memory  Memory
}

// WithEngineDevices merges the AI engine's device list into the profile. The engine has the last word:
// cards it does not list are never chosen, and its memory figures replace our estimates, up to what the card has of its own. Do not call it when the engine could not be asked.
func WithEngineDevices(p Profile, devices []EngineDevice) Profile {
	p.GPUs = slices.Clone(p.GPUs)
	for i := range p.GPUs {
		p.GPUs[i].Engine, p.GPUs[i].Unusable = nil, true
	}
	type use struct{ backend, gpu string }
	taken := map[use]bool{} // two equal cards need two entries of the same backend
	for _, d := range devices {
		i := slices.IndexFunc(p.GPUs, func(g GPU) bool {
			// Linux often knows a card only by its maker.
			same := sameName(g.Name, d.Name) || g.Name == "" && g.Vendor == vendorByName(d.Name)
			return same && !taken[use{d.Backend, g.ID}]
		})
		if i < 0 {
			g := GPU{ID: "engine-" + d.ID, Name: d.Name, Vendor: vendorByName(d.Name)}
			g.Kind = kindOf(g.Vendor, g.Name, d.Memory.Total)
			i, p.GPUs = len(p.GPUs), append(p.GPUs, g)
		}
		g := &p.GPUs[i]
		taken[use{d.Backend, g.ID}] = true
		g.Name, g.Engine, g.Unusable = cmp.Or(g.Name, d.Name), append(g.Engine, d.ID), false
		switch {
		case d.Memory.Total <= 0:
		case g.Kind == Unified:
			if len(g.Engine) == 1 || d.Memory.Total > g.Limit { // another backend may see less of the same memory
				g.Limit = d.Memory.Total
			}
			g.Estimated = false
		case g.Memory.Total > 0 && !g.Estimated: // the maker's own library reads the card at this moment; the list may be older
		default:
			total := d.Memory.Total
			if g.Kind == Discrete && g.Memory.Total > 0 {
				total = min(total, g.Memory.Total) // for graphics inside the processor the engine adds the RAM they may borrow
			}
			g.Memory, g.Estimated = Memory{total, min(cmp.Or(g.Memory.Free, d.Memory.Free), total)}, false
		}
	}
	return WithOverride(p, p.Override)
}

// EngineDevice is the name the engine uses for the card in use, empty when it was not asked or the processor does the work.
// Without it the engine spreads a model over all cards, also over the slow one inside the processor.
func (p Profile) EngineDevice() string {
	i := slices.IndexFunc(p.GPUs, func(g GPU) bool { return g.ID == p.GPU })
	if p.GPU == "" || i < 0 || len(p.GPUs[i].Engine) == 0 {
		return ""
	}
	names := p.GPUs[i].Engine
	for _, fast := range []string{"CUDA", "ROCm"} { // the makers' own way is faster than Vulkan on the same card
		if j := slices.IndexFunc(names, func(n string) bool { return strings.HasPrefix(n, fast) }); j >= 0 {
			return names[j]
		}
	}
	return names[0]
}

// sameName compares card names, which sources write with or without marks and the maker's name.
func sameName(a, b string) bool {
	a, b = plainName(a), plainName(b)
	return a != "" && b != "" && (a == b || strings.HasSuffix(a, " "+b) || strings.HasSuffix(b, " "+a))
}

func plainName(s string) string {
	s = strings.NewReplacer("(r)", " ", "(tm)", " ", "®", " ", "™", " ").Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}

func vendorByName(name string) string {
	words := strings.Fields(plainName(name))
	for _, m := range []struct{ word, vendor string }{{"nvidia", NVIDIA}, {"geforce", NVIDIA}, {"amd", AMD}, {"radeon", AMD}, {"intel", Intel}, {"apple", Apple}} {
		if slices.Contains(words, m.word) {
			return m.vendor
		}
	}
	return OtherVendor
}
