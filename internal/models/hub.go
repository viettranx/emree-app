// Package models answers which language models suit this machine, which are installed, and how to open one.
package models

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"localai/internal/basalt"
	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/engines"
	"localai/internal/fit"
	"localai/internal/hardware"
	"localai/internal/llm"
)

// ErrUnknown means the model is not in the list, or does not serve the role.
var ErrUnknown = errors.New("no such model for this work")

// Roles are the kinds of work this package looks after. The other models of the catalogue come with their own work.
var Roles = []llm.Role{llm.Chat, llm.Translate, llm.Speech, llm.Read}

const probeTime = 5 * time.Second

// readWindow holds the longest page and its picture.
const readWindow = 16 << 10

// Options connects the hub to the rest of the app. The functions are asked each time, so a changed setting counts at once.
type Options struct {
	List      func() *catalogue.List
	Downloads *downloads.Manager
	Probe     func(ctx context.Context) hardware.Profile
	Setting   func(key string) string
	Engine    func() string // full path of llama-server
	// Basalt gives the program of an engine pack that came with a model, and may take some seconds. Nil means such models are never used.
	Basalt func(ctx context.Context, e *catalogue.Engine, model string) (string, error)
	// OnBroken hears, once for each model, that the engine a model brings does not run here.
	OnBroken func(id string)
	// SystemReads is true where the system itself reads the words in pictures, so that no model is needed for it.
	SystemReads bool
	DB          *sql.DB
	Version     string // of the app, which brings the engine
}

// Hub is safe for use from several goroutines.
type Hub struct {
	o     Options
	rules fit.Rules

	mu     sync.Mutex
	loaded map[string]opened // what the engine has open, by model
	device string            // the one models were last opened on
	pushed map[string]int    // how many more layers than calculated had to give up their experts, by model; until the app starts again
	broken map[string]bool   // models with an engine of their own that did not run; until the app starts again
	last   *hardware.Profile // for questions about the size of the machine, which stays the same
}

// opened remembers how a model was opened. The answer for it must stay the same while it is loaded, although it now fills the memory itself.
type opened struct {
	launch   engines.Launch
	need     int64
	inRAM    int64 // held in main memory next to the card
	expert   int64 // size of the experts of one layer
	perToken int64 // memory of the window
	key      string
	ready    bool
	// The engine steps down when memory is short. This is the step it is at.
	window  int
	cpu     bool
	experts int
}

// serves is false when the model has to be opened again. Once it can read pictures it stays that way: opening it again would only cost time.
func (o opened) serves(key string, look bool) bool {
	return o.key == key && (o.launch.Vision != "" || !look)
}

// New returns a hub.
func New(o Options) *Hub {
	return &Hub{o: o, rules: fit.DefaultRules(), loaded: map[string]opened{}, broken: map[string]bool{}, pushed: map[string]int{}}
}

// Engine keeps track of what is loaded. It is meant for engines.Config.OnState.
func (h *Hub) Engine(s engines.State) {
	h.mu.Lock()
	defer h.mu.Unlock()
	o, ok := h.loaded[s.Model]
	if !ok || s.Wanted != o.launch.Window || s.Vision != (o.launch.Vision != "") {
		return // the end of an engine that was opened in another way before; what was chosen since then must stay
	}
	// With pictures it needs more, so a failure then says nothing about the model without them.
	if s.Reason == "memory" && !s.Vision && o.window > 0 && (s.Phase == engines.Failed || s.Window != o.window || s.CPUOnly != o.cpu) {
		h.noteFailure(s.Model, o.window, o.cpu)
	}
	o.window, o.cpu, o.experts, o.ready = s.Window, s.CPUOnly, s.Experts, s.Phase == engines.Ready
	if more := s.Experts - o.launch.Experts; o.ready && s.Reason == "memory" && more > 0 {
		h.pushed[s.Model] += more // the next start begins there
	}
	h.loaded[s.Model] = o
	if s.Phase == engines.Failed && o.launch.Basalt {
		h.fails(s.Model)
	}
	if s.Phase == engines.Stopped || s.Phase == engines.Failed {
		delete(h.loaded, s.Model)
	}
}

func (h *Hub) engine() (string, error) {
	path := h.o.Engine()
	if st, err := os.Stat(path); path == "" || err != nil || !st.Mode().IsRegular() {
		return "", llm.ErrNoEngine
	}
	return path, nil
}

// Resolve chooses the model for a role among the installed ones. It is meant for engines.Config.Resolve.
func (h *Hub) Resolve(ctx context.Context, role llm.Role) (engines.Launch, error) {
	binary, err := h.engine()
	if err != nil {
		return engines.Launch{}, err
	}
	files, err := h.installed(ctx)
	if err != nil {
		return engines.Launch{}, err
	}
	md, err := h.choose(ctx, h.known(ctx), role, files)
	if err != nil {
		return engines.Launch{}, err
	}
	if md.Engine != "" {
		if binary, err = h.o.Basalt(ctx, h.o.List().Engine(md.Engine), md.ID); err != nil {
			if ctx.Err() != nil {
				return engines.Launch{}, ctx.Err()
			}
			h.mu.Lock()
			h.fails(md.ID)
			h.mu.Unlock()
			return h.Resolve(ctx, role) // without this one
		}
	}
	level := h.o.Setting("engine.context_tokens")
	key := binary + "|" + files[md.ID] + "|" + level
	h.mu.Lock()
	o, ok := h.loaded[md.ID]
	h.mu.Unlock()
	look := role == llm.Look || role == llm.Hear || role == llm.Read // one file has both parts
	if ok && o.serves(key, look) {
		return o.launch, nil
	}
	vision := ""
	if md.Engine != "" {
		vision = files[md.ID] // one file holds all, so a picture never makes it open again
	} else if look {
		if vision, err = h.visionFile(ctx, md, role); err != nil {
			return engines.Launch{}, err
		}
	}
	table, err := h.partFile(ctx, md, "table")
	if err != nil {
		return engines.Launch{}, err
	}
	p := h.probe(ctx) // before the lock: a slow driver must not hold up the engine
	if md.Engine == "" {
		if now, err := h.engine(); err != nil || now != binary {
			return h.Resolve(ctx, role) // a faster engine arrived meanwhile, and it has other names for the cards
		}
	}
	runs, err := h.runs(ctx, p)
	if err != nil {
		return engines.Launch{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.device = device(p)
	if o, ok := h.loaded[md.ID]; ok && o.serves(key, look) {
		return o.launch, nil
	}
	m := h.freeNow(p)
	res := h.window(m, *md, level, fit.Ask{Measured: runs, Vision: look})
	if res.Status == fit.Locked && !busy(res) {
		return engines.Launch{}, llm.ErrNoMemory
	}
	// A model that is only short of free memory now is still tried: the engine steps down by itself, and the system may free some.
	l := engines.Launch{Model: md.ID, Binary: binary, File: files[md.ID], Table: table, Vision: vision, VisionOnCPU: res.VisionOnCPU, Window: res.Context, Layers: engines.AllLayers, Device: p.EngineDevice(), Basalt: md.Engine != ""}
	if res.On == fit.OnCPU {
		l.Layers = 0
	}
	fm := figures(*md)
	if res.On == fit.OnGPU && !m.Unified && fm.ExpertLayers > 0 {
		l.MaxExperts = h.rules.MostAside(m, fm)
		l.Experts = min(res.ExpertLayers+h.pushed[md.ID], max(l.MaxExperts, res.ExpertLayers))
	}
	if role == llm.Read {
		l.Reader, l.Window = true, readWindow
	}
	h.loaded[md.ID] = opened{
		launch: l, need: res.Need + res.InRAM - int64(l.Experts)*fm.ExpertSize, inRAM: int64(l.Experts) * fm.ExpertSize,
		expert: fm.ExpertSize, perToken: fm.CachePer16k / (16 << 10), key: key,
	}
	return l, nil
}

func busy(r fit.Result) bool {
	return slices.ContainsFunc(r.Reasons, func(x fit.Reason) bool { return x.Code == fit.MemoryInUse })
}

// window applies the level the person chose, or picks one. A chosen level that does not fit falls back to the automatic one.
func (h *Hub) window(m fit.Machine, md catalogue.Model, level string, ask fit.Ask) fit.Result {
	if n, err := strconv.Atoi(strings.TrimSuffix(level, "k")); err == nil {
		if r := h.rules.Check(m, figures(md), n<<10, ask); r.Status != fit.Locked {
			return r
		}
	}
	return h.rules.AutoContext(m, figures(md), ask)
}

// choose returns the model for a role: the one the assistant or the person picked if it is installed, otherwise the best one that is.
// The choice looks at the size of the machine and not at the memory that is free at this moment, so it does not change from one question to the next.
func (h *Hub) choose(ctx context.Context, p hardware.Profile, role llm.Role, files map[string]string) (*catalogue.Model, error) {
	list := h.o.List()
	files = h.runnable(p, files)
	if role == llm.Hear {
		// A small speech model answers at once, needs no room on the card and leaves the model of the chat alone.
		if i := slices.IndexFunc(list.Models, func(o catalogue.Model) bool {
			return o.Memory.Processor && files[o.ID] != "" && serves(&o, llm.Speech)
		}); i >= 0 {
			return &list.Models[i], nil
		}
	}
	if role == llm.Look || role == llm.Hear {
		// The model of the chat goes first, so that a picture does not change who answers.
		md, err := h.choose(ctx, p, llm.Chat, files)
		if err != nil {
			return md, err
		}
		if md.Engine != "" {
			// The same model on the usual engine sees four times as much of a picture. With less, some names on a list lose their accents.
			if i := slices.IndexFunc(list.Models, func(o catalogue.Model) bool {
				return o.Engine == "" && o.Family == md.Family && files[o.ID] != "" && serves(&o, role)
			}); i >= 0 {
				return &list.Models[i], nil
			}
		}
		if serves(md, role) {
			return md, nil
		}
	}
	if role == llm.Chat || role == llm.Speech {
		if md := list.Find(llm.Preferred(ctx)); md != nil && files[md.ID] != "" && serves(md, role) {
			return md, nil
		}
	}
	chosen := "" // nobody chooses a model to look or to hear with, so there is no setting for these
	if role != llm.Look && role != llm.Hear {
		chosen = h.o.Setting("models." + string(role))
	}
	if md := list.Find(chosen); md != nil && files[md.ID] != "" && serves(md, role) {
		return md, nil
	}
	if role == llm.Translate {
		// The model of the chat translates when it is good at it: one download, and nothing to swap in the memory.
		if md, err := h.choose(ctx, p, llm.Chat, files); err == nil && serves(md, role) {
			return md, nil
		}
	}
	var have, listed []fit.Model
	for i := range list.Models {
		if md := &list.Models[i]; files[md.ID] != "" && serves(md, role) {
			if md.Status == catalogue.Listed {
				listed = append(listed, figures(*md))
				continue
			}
			have = append(have, figures(*md))
		}
	}
	if len(have) == 0 { // what is never recommended is only taken by itself when there is nothing else
		have = listed
	}
	res, ok := h.rules.Choose(whole(p), have, fit.Ask{})
	if !ok {
		if role == llm.Translate {
			return h.choose(ctx, p, llm.Chat, files) // a chat model translates too, only less well
		}
		if role == llm.Hear {
			if md := h.lightest(p, files); md != nil {
				return md, nil
			}
		}
		if role == llm.Look || role == llm.Hear {
			return nil, lacking(role)
		}
		return nil, llm.ErrNoModel
	}
	return list.Find(res.Model), nil
}

// lightest returns the smallest installed speech model, or nil. It hears for a chat model that cannot: a sentence has to be there at once, and there should be room for both.
func (h *Hub) lightest(p hardware.Profile, files map[string]string) *catalogue.Model {
	var out *catalogue.Model
	least := int64(0)
	for i, list := 0, h.o.List(); i < len(list.Models); i++ {
		md := &list.Models[i]
		if files[md.ID] == "" || !serves(md, llm.Speech) {
			continue
		}
		if need := h.rules.AutoContext(whole(p), figures(*md), fit.Ask{}).Need; out == nil || need < least {
			out, least = md, need
		}
	}
	return out
}

// runnable leaves out the installed models whose own engine does not run here.
func (h *Hub) runnable(p hardware.Profile, files map[string]string) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := maps.Clone(files)
	for _, md := range h.o.List().Models {
		if md.Engine != "" && (h.broken[md.ID] || !h.suits(p, &md)) {
			delete(out, md.ID)
		}
	}
	return out
}

func (h *Hub) suits(p hardware.Profile, md *catalogue.Model) bool {
	return h.o.Basalt != nil && basalt.Suits(p, h.o.List().Engine(md.Engine))
}

// fails notes once that the own engine of a model does not run here. h.mu is held.
func (h *Hub) fails(id string) {
	if h.broken[id] {
		return
	}
	h.broken[id] = true
	if h.o.OnBroken != nil {
		go h.o.OnBroken(id)
	}
}

// OwnEngine says whether a model runs on Basalt instead of the usual engine.
func (h *Hub) OwnEngine(id string) bool {
	list := h.o.List()
	md := list.Find(id)
	if md == nil {
		return false
	}
	e := list.Engine(md.Engine)
	return e != nil && e.Kind == "basalt"
}

// Ordinary returns the model that does the same on the usual engine as one that brings its own, or nothing.
// Of several compression levels it takes the one that runs best here, or else the lightest.
func (h *Hub) Ordinary(ctx context.Context, id string) string {
	list := h.o.List()
	md := list.Find(id)
	if md == nil || md.Engine == "" {
		return ""
	}
	m := whole(h.known(ctx))
	out, found := "", fit.Result{}
	for _, o := range list.Models {
		if o.Engine != "" || o.Family != md.Family || !o.Downloadable() {
			continue
		}
		res := h.rules.AutoContext(m, figures(o), fit.Ask{})
		if out == "" || res.Ease() > found.Ease() || res.Ease() == found.Ease() && res.Status != fit.Ready && res.Need < found.Need {
			out, found = o.ID, res
		}
	}
	return out
}

func serves(md *catalogue.Model, role llm.Role) bool { return slices.Contains(md.Roles, string(role)) }

func lacking(role llm.Role) error {
	if role == llm.Hear {
		return llm.ErrNoEar
	}
	return llm.ErrNoLook
}

// visionFile returns the part of an installed model that reads pictures and, for some models, hears.
func (h *Hub) visionFile(ctx context.Context, md *catalogue.Model, role llm.Role) (string, error) {
	path, err := h.partFile(ctx, md, "vision")
	if err == nil && path == "" {
		err = lacking(role)
	}
	return path, err
}

// partFile returns the installed file of a model that is the named part, or nothing.
func (h *Hub) partFile(ctx context.Context, md *catalogue.Model, part string) (string, error) {
	rows, err := h.o.Downloads.Installed(ctx)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r.Model == md.ID && r.Present && slices.ContainsFunc(md.Files, func(f catalogue.File) bool { return f.Part == part && f.Name == r.File }) {
			return r.Path, nil
		}
	}
	return "", nil
}

// installed returns the main file of every model whose files are all there.
func (h *Hub) installed(ctx context.Context) (map[string]string, error) {
	rows, err := h.o.Downloads.Installed(ctx)
	if err != nil {
		return nil, err
	}
	have := map[string]map[string]string{}
	for _, r := range rows {
		if !r.Present {
			continue
		}
		if have[r.Model] == nil {
			have[r.Model] = map[string]string{}
		}
		have[r.Model][r.File] = r.Path
	}
	out := map[string]string{}
	for _, md := range h.o.List().Models {
		main := ""
		for _, f := range md.Files {
			if have[md.ID][f.Name] == "" {
				main = ""
				break
			}
			if f.Part == "main" && main == "" {
				main = have[md.ID][f.Name]
			}
		}
		if main != "" {
			out[md.ID] = main
		}
	}
	return out, nil
}

func (h *Hub) probe(ctx context.Context) hardware.Profile {
	ctx, stop := context.WithTimeout(ctx, probeTime)
	defer stop()
	p := h.o.Probe(ctx)
	if p.RAM.Total > 0 {
		h.mu.Lock()
		h.last = &p
		h.mu.Unlock()
	}
	return p
}

// Profile is the machine as it was seen last. What was free then no longer counts.
func (h *Hub) Profile(ctx context.Context) hardware.Profile { return h.known(ctx) }

// known is the machine as it was seen last. Only its sizes may be used, not what was free then.
func (h *Hub) known(ctx context.Context) hardware.Profile {
	h.mu.Lock()
	p := h.last
	h.mu.Unlock()
	if p != nil {
		return *p
	}
	return h.probe(ctx)
}

// whole is the machine as if nothing else were running.
func whole(p hardware.Profile) fit.Machine {
	mem, unified := p.ModelMemory()
	return fit.Machine{Device: fit.Room{Total: mem.Total}, Unified: unified, RAM: fit.Room{Total: p.RAM.Total}}
}

// freeNow counts what other programs use. What our own loaded models hold counts as free: they leave before another one comes. h.mu is held.
func (h *Hub) freeNow(p hardware.Profile) fit.Machine {
	mem, unified := p.ModelMemory()
	m := fit.Machine{Device: fit.Room(mem), Unified: unified, RAM: fit.Room(p.RAM)}
	give := func(r *fit.Room, n int64) {
		if r.Free > 0 {
			r.Free = min(r.Free+n, r.Total)
		}
	}
	for _, o := range h.loaded {
		if !o.ready {
			continue
		}
		used := o.need - int64(o.launch.Window-o.window)*o.perToken
		moved := int64(o.experts-o.launch.Experts) * o.expert // after the start, because the card was short
		switch {
		case o.cpu:
			give(&m.RAM, used+o.inRAM)
		case unified:
			give(&m.Device, used)
			give(&m.RAM, used)
		default:
			give(&m.Device, used-moved)
			give(&m.RAM, o.inRAM+moved)
		}
	}
	return m
}

// figures turns a catalogue entry into what the fit rule needs.
func figures(md catalogue.Model) fit.Model {
	gib := func(v float64) int64 { return int64(v * fit.GiB) }
	out := fit.Model{
		ID: md.ID, Family: md.Family, Precision: precision(md.Quant), Rank: md.Quality.Tier,
		CachePer16k: gib(md.Memory.KVGiBPer16K), Work: gib(md.Memory.WorkGiB), ContextMax: md.Context.Max,
		VisionWork: gib(md.Memory.VisionWorkGiB), ExpertLayers: md.Memory.ExpertLayers, ExpertSize: gib(md.Memory.ExpertGiB),
	}
	for _, f := range md.Files {
		switch f.Part {
		case "main":
			out.File += f.Size
		case "vision":
			out.Vision += f.Size
		}
	}
	out.Small = md.Memory.Processor
	out.CardOnly = serves(&md, llm.Read) || md.Engine != ""
	if md.Engine != "" {
		out.Precision = 1 // where it runs it goes before the other levels of the same model
	}
	if least := gib(md.Memory.DeviceGiB); least > 0 {
		out.File = min(out.File, least)
	}
	if peak := gib(md.Memory.PeakGiB); peak > 0 {
		out.Fixed, out.Work, out.Vision = true, max(0, peak-out.File), 0 // the peak holds every part
	}
	return out
}

// precision reads the bits from names such as Q4_K_M, Q8_0 and F16.
func precision(quant string) int {
	digits, _, _ := strings.Cut(strings.TrimLeft(quant, "QFBI"), "_")
	n, _ := strconv.Atoi(digits)
	return n
}

// Listener is an installed model that writes down recordings.
type Listener struct {
	Model string
	File  string
	Need  int64 // bytes of memory
	CPU   bool  // the graphics device has no room for it
}

// Listener chooses the model for recordings among the installed ones. It gives llm.ErrNoModel when there is none and llm.ErrNoMemory when none can run here.
func (h *Hub) Listener(ctx context.Context) (Listener, error) {
	return h.listener(ctx, llm.Speech)
}

// Ear returns the speech model that hears the person in the chat, or an empty one when a model of the chat hears by itself.
func (h *Hub) Ear(ctx context.Context) (Listener, error) { return h.listener(ctx, llm.Hear) }

func (h *Hub) listener(ctx context.Context, role llm.Role) (Listener, error) {
	files, err := h.installed(ctx)
	if err != nil {
		return Listener{}, err
	}
	p := h.known(ctx)
	md, err := h.choose(ctx, p, role, files)
	if err != nil || !serves(md, llm.Speech) {
		return Listener{}, err
	}
	res := h.rules.AutoContext(whole(p), figures(*md), fit.Ask{})
	if res.Status == fit.Locked {
		return Listener{}, llm.ErrNoMemory
	}
	need := res.Need
	if m := whole(p); md.Memory.Processor && !m.Unified && m.Device.Total > 0 {
		need = 0 // the other models are on the card, and this one is not
	}
	return Listener{Model: md.ID, File: files[md.ID], Need: need, CPU: res.On == fit.OnCPU}, nil
}

// Beside reports whether the model for a role fits into the memory next to something that needs so many bytes.
func (h *Hub) Beside(ctx context.Context, role llm.Role, need int64) bool {
	files, err := h.installed(ctx)
	if err != nil {
		return false
	}
	p := h.known(ctx)
	md, err := h.choose(ctx, p, role, files)
	if err != nil {
		return true // it will not be loaded
	}
	res := h.rules.AutoContext(whole(p), figures(*md), fit.Ask{Vision: role == llm.Look || role == llm.Hear})
	return res.Need+need <= res.Usable
}
