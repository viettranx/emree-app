package models

import (
	"cmp"
	"context"
	"slices"

	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/driver"
	"localai/internal/fit"
	"localai/internal/hardware"
	"localai/internal/lang"
	"localai/internal/llm"
)

// View is everything the models page shows.
type View struct {
	Machine Machine `json:"machine"`
	// EngineReady is false when this build has no program to run models with. Models can be fetched, but not used.
	EngineReady bool    `json:"engine_ready"`
	Models      []Model `json:"models"`
}

// Machine is the short summary for people. Zero means unknown.
type Machine struct {
	System string `json:"system"`
	CPU    string `json:"cpu"`
	RAM    int64  `json:"ram"`
	Vendor string `json:"vendor"` // of GPU, or of Unused when there is no GPU
	GPU    string `json:"gpu"`    // empty when models run on the processor
	// GPUMemory is the memory of a separate card. Unified means it is shared with the RAM.
	GPUMemory int64 `json:"gpu_memory"`
	Unified   bool  `json:"unified"`
	// Unused is a card with its own memory that the AI engine cannot use, so the models run elsewhere. Usually its driver is old or a file is missing.
	Unused string `json:"unused"`
	// Driver says what is wrong with the driver of an unused NVIDIA card: "missing", "old", or nothing when it is something else.
	Driver        string `json:"driver"`
	DriverVersion string `json:"driver_version"`
	DiskFree      int64  `json:"disk_free"`
}

// Model is one entry, at one compression level.
type Model struct {
	ID        string   `json:"id"`
	Family    string   `json:"family"`
	Name      string   `json:"name"`
	Quant     string   `json:"quant"`
	Tier      int      `json:"tier"`
	Label     string   `json:"label"`
	Size      int64    `json:"size"` // to download, in bytes
	Roles     []string `json:"roles"`
	Starter   bool     `json:"starter"` // offered at the first start
	Installed bool     `json:"installed"`
	// Measured is true when our own tests passed. Otherwise quality is only what others report.
	Measured bool `json:"measured"`
	// Offered is false when the entry still lacks a checked figure, so it cannot be fetched.
	Offered bool `json:"offered"`
	// OwnEngine is set when the model brings a faster engine for this card. Broken means that engine did not run, so the model is not used.
	OwnEngine bool `json:"own_engine"`
	Broken    bool `json:"broken"`
	// Voice marks the small model for speaking in the chat, Hears the one that does it right now. Nobody chooses it by hand.
	Voice bool `json:"voice"`
	Hears bool `json:"hears"`
	// BestFor lists the roles for which this is our suggestion on this machine, UsedFor those it would serve right now.
	BestFor   []string            `json:"best_for"`
	UsedFor   []string            `json:"used_for"`
	ChosenFor []string            `json:"chosen_for"` // roles for which the person picked it by hand
	Fit       fit.Result          `json:"fit"`
	Download  *downloads.Progress `json:"download"`
}

// View puts the page together.
func (h *Hub) View(ctx context.Context) (View, error) {
	files, err := h.installed(ctx)
	if err != nil {
		return View{}, err
	}
	running, err := h.o.Downloads.List(ctx)
	if err != nil {
		return View{}, err
	}
	_, engineErr := h.engine()
	p := h.probe(ctx)
	runs, err := h.runs(ctx, p)
	if err != nil {
		return View{}, err
	}
	m := whole(p)
	out := View{Machine: summary(p), EngineReady: engineErr == nil, Models: []Model{}}
	list := h.o.List()
	for i := range list.Models {
		md := &list.Models[i]
		installed := files[md.ID] != ""
		if h.o.SystemReads && serves(md, llm.Read) || !slices.ContainsFunc(Roles, func(r llm.Role) bool { return serves(md, r) }) || md.Status == catalogue.Withdrawn && !installed || md.Engine != "" && !installed && !h.suits(p, md) {
			continue
		}
		v := Model{
			ID: md.ID, Family: md.Family, Name: md.NameVI, Quant: md.Quant, Tier: md.Quality.Tier, Label: lang.T(md.Quality.LabelVI),
			Size: md.Size(), Starter: md.Starter, Installed: installed, Measured: md.Quality.Gate == "passed", Offered: md.Downloadable(),
			OwnEngine: md.Engine != "", Voice: md.Memory.Processor && serves(md, llm.Speech), Broken: h.isBroken(md.ID),
			Roles: []string{}, BestFor: []string{}, UsedFor: []string{}, ChosenFor: []string{},
			Fit: h.rules.AutoContext(m, figures(*md), fit.Ask{Measured: runs}),
		}
		for _, r := range Roles {
			if !serves(md, r) {
				continue
			}
			v.Roles = append(v.Roles, string(r))
			if installed && h.o.Setting("models."+string(r)) == md.ID {
				v.ChosenFor = append(v.ChosenFor, string(r))
			}
		}
		if j := slices.IndexFunc(running, func(p downloads.Progress) bool { return p.ID == md.ID }); j >= 0 {
			v.Download = &running[j]
		}
		out.Models = append(out.Models, v)
	}
	for _, r := range Roles {
		mark(out.Models, h.suggest(p, r), func(v *Model) { v.BestFor = append(v.BestFor, string(r)) })
		if md, err := h.choose(ctx, p, r, files); err == nil {
			mark(out.Models, md.ID, func(v *Model) { v.UsedFor = append(v.UsedFor, string(r)) })
		}
	}
	if md, err := h.choose(ctx, p, llm.Hear, files); err == nil {
		mark(out.Models, md.ID, func(v *Model) { v.Hears = true })
	}
	return out, nil
}

func (h *Hub) isBroken(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.broken[id]
}

func mark(list []Model, id string, set func(*Model)) {
	if i := slices.IndexFunc(list, func(v Model) bool { return v.ID == id }); i >= 0 {
		set(&list[i])
	}
}

// suggest says what to fetch for a role.
func (h *Hub) suggest(p hardware.Profile, role llm.Role) string {
	if id := h.ownFirst(p, role, func(md *catalogue.Model) bool { return md.Starter && md.Downloadable() }); id != "" {
		return id
	}
	return h.best(whole(p), role)
}

// best takes the usual engine: among the starters if the role has any that run here, and there among the models our tests passed,
// or among all that can be fetched while none has.
func (h *Hub) best(m fit.Machine, role llm.Role) string {
	if id := h.bestOf(m, role, true); id != "" {
		return id
	}
	return h.bestOf(m, role, false)
}

// ownFirst returns the best model with an engine of its own, of those that may be taken, on a machine where that engine goes before the usual one:
// on ARM with a Blackwell card, where Basalt was measured to be the faster one for the same model. Elsewhere it is only an offer.
func (h *Hub) ownFirst(p hardware.Profile, role llm.Role, may func(md *catalogue.Model) bool) string {
	if p.Arch != "arm64" {
		return ""
	}
	var own []fit.Model
	list := h.o.List()
	for i := range list.Models {
		if md := &list.Models[i]; md.Engine != "" && serves(md, role) && may(md) && !h.isBroken(md.ID) && h.suits(p, md) {
			own = append(own, figures(*md))
		}
	}
	if res, ok := h.rules.Choose(whole(p), own, fit.Ask{}); ok && res.Status == fit.Ready {
		return res.Model
	}
	return ""
}

func (h *Hub) bestOf(m fit.Machine, role llm.Role, starters bool) string {
	var tested, any []fit.Model
	list := h.o.List()
	for i := range list.Models {
		md := &list.Models[i]
		if !serves(md, role) || !md.Downloadable() || md.Engine != "" || md.Status == catalogue.Listed || starters && !md.Starter {
			continue
		}
		any = append(any, figures(*md))
		if md.Status == catalogue.Default {
			tested = append(tested, figures(*md))
		}
	}
	if len(tested) > 0 {
		any = tested
	}
	if res, ok := h.rules.Choose(m, any, fit.Ask{}); ok && res.Status != fit.Locked {
		return res.Model
	}
	return ""
}

// Reads says whether the words in pictures can be read on this machine, with a model that is installed or can be fetched.
func (h *Hub) Reads(ctx context.Context) bool {
	return h.o.SystemReads || h.Chosen(ctx, llm.Read) != "" || h.suggest(h.known(ctx), llm.Read) != ""
}

// Shared says whether chat and translation use the same installed model, so that no swap is needed between them.
func (h *Hub) Shared(ctx context.Context) bool {
	files, err := h.installed(ctx)
	if err != nil {
		return false
	}
	p := h.known(ctx)
	a, errA := h.choose(ctx, p, llm.Chat, files)
	b, errB := h.choose(ctx, p, llm.Translate, files)
	return errA == nil && errB == nil && a.ID == b.ID
}

// Chosen names the model that would do the work of a role now, or nothing when there is none.
func (h *Hub) Chosen(ctx context.Context, role llm.Role) string {
	files, err := h.installed(ctx)
	if err != nil {
		return ""
	}
	md, err := h.choose(ctx, h.known(ctx), role, files)
	if err != nil {
		return ""
	}
	return md.ID
}

// CanUse says whether a model may be picked by hand for a role: it is listed for it and installed.
func (h *Hub) CanUse(ctx context.Context, role llm.Role, id string) error {
	files, err := h.installed(ctx)
	if err != nil {
		return err
	}
	if md := h.o.List().Find(id); md == nil || files[id] == "" || !slices.Contains(Roles, role) || !serves(md, role) {
		return ErrUnknown
	}
	return nil
}

var unnamed = map[string]string{hardware.NVIDIA: "card NVIDIA", hardware.AMD: "card AMD", hardware.Intel: "card Intel"}

func summary(p hardware.Profile) Machine {
	out := Machine{System: p.OS.Name + " " + p.OS.Version, CPU: p.CPU.Name, RAM: p.RAM.Total, DiskFree: p.DiskFree}
	for _, g := range p.GPUs {
		if g.Unusable && g.Kind != hardware.Integrated && out.Unused == "" {
			if out.GPU == "" {
				out.Vendor = g.Vendor
			}
			if g.Vendor == hardware.NVIDIA {
				out.DriverVersion = g.Driver
				if g.Driver == "" {
					out.Driver = "missing"
				} else if driver.Major(g.Driver) < driver.Least {
					out.Driver = "old"
				}
			}
			out.Unused = cmp.Or(g.Name, lang.T(unnamed[g.Vendor]), lang.T("card đồ hoạ")) // Linux knows no name without the driver
		}
		if g.ID == p.GPU {
			out.Vendor, out.GPU, out.GPUMemory, out.Unified = g.Vendor, g.Name, g.Memory.Total, g.Kind == hardware.Unified
		}
	}
	return out
}
