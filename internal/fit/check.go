package fit

// Ask is what the model is wanted for.
type Ask struct {
	Vision   bool    // pictures have to be read too
	Comfort  float64 // tokens per second below which the job counts as slow; zero means not known
	Measured []Measured
}

// Result is the answer for one model at one context window.
type Result struct {
	Model   string   `json:"model"`
	Context int      `json:"context"`
	Status  Status   `json:"status"`
	Reasons []Reason `json:"reasons"`
	On      Place    `json:"on"`
	// VisionOnCPU means the model fits on the card only while its picture part stays in main memory, where it is slow.
	VisionOnCPU bool `json:"vision_on_cpu"`
	Tight       bool `json:"tight"`
	// ExpertLayers is the number of layers whose experts stay in main memory, where they take InRAM bytes. Need is then what the card holds.
	ExpertLayers int   `json:"expert_layers"`
	InRAM        int64 `json:"in_ram"`
	Need         int64 `json:"need"`
	Usable       int64 `json:"usable"`
	// MemoryEstimated and SpeedEstimated are set until exactly this was tried on this machine.
	MemoryEstimated bool `json:"memory_estimated"`
	SpeedEstimated  bool `json:"speed_estimated"`
	// Zero means unknown.
	OutputTPS   float64 `json:"output_tps"`
	ReadSeconds float64 `json:"read_seconds"` // to read a full window
	Lowest      *Lowest `json:"lowest,omitempty"`
}

// Lowest names the smallest machines on which it would run, in GB. Any one of them is enough. Zero means none on the list.
type Lowest struct {
	GPU int `json:"gpu"`
	Mac int `json:"mac"`
	RAM int `json:"ram"` // without a graphics card, slowly
}

func (r *Result) because(code string, values map[string]float64) {
	r.Reasons = append(r.Reasons, Reason{code, values})
}

func (r *Result) lock(code string, values map[string]float64) {
	r.Status = Locked
	r.because(code, values)
}

// Check applies the rule to one context window. A choice by hand is accepted only when the result is not Locked.
func (r Rules) Check(m Machine, md Model, context int, ask Ask) Result {
	on := r.place(m, md, ask)
	out := Result{Model: md.ID, Context: context, Status: Ready, Reasons: []Reason{}, On: on}
	limit, usable := r.usable(m, on)
	out.Usable = usable

	vision := ask.Vision && md.Vision > 0
	need, exact := r.need(md, on, context, vision, ask.Measured)
	ramLimit, ramNow := r.usable(m, OnCPU)
	layers, fits := r.aside(m, md, on, need, usable, ramNow)
	// On a Mac and without a card, the picture part is in the same memory wherever it runs.
	if vision && on == OnGPU && !m.Unified && !fits {
		vision, out.VisionOnCPU = false, true
		need, exact = r.need(md, on, context, false, ask.Measured)
		need += md.VisionWork
		layers, fits = r.aside(m, md, on, need, usable, ramNow)
	}
	missing := need - usable
	if !fits {
		// It may still work when other programs are closed.
		if n, ever := r.aside(m, md, on, need, limit, ramLimit); ever {
			layers = n
			missing = max(missing-int64(n)*md.ExpertSize, int64(n)*md.ExpertSize-ramNow)
		} else {
			layers = 0
		}
	}
	out.ExpertLayers, out.InRAM = layers, int64(layers)*md.ExpertSize
	need -= out.InRAM
	out.Need, out.MemoryEstimated = need, !exact
	measured := r.speed(&out, m, md, ask)

	failed := failedAt(md, on, context, vision, ask.Measured)
	size := map[string]float64{"need": float64(need), "usable": float64(usable)}
	switch {
	case md.ContextMax > 0 && context > md.ContextMax:
		out.lock(ContextTooLong, map[string]float64{"limit": float64(md.ContextMax)})
	case limit == 0 && md.CardOnly && m.RAM.Total > 0: // no card at all
		out.lock(MemoryTooSmall, size)
		out.Lowest = r.lowest(m, md, need, false, false)
	case limit == 0:
		out.lock(MemoryUnknown, map[string]float64{"need": float64(need)})
	case need > limit:
		size["usable"] = float64(limit)
		out.lock(MemoryTooSmall, size)
		out.Lowest = r.lowest(m, md, need, out.VisionOnCPU, on == OnCPU)
	case failed > 0:
		out.lock(TrialFailed, map[string]float64{"context": float64(failed)})
	case !fits:
		// A bigger machine is not the answer here, so none is named.
		size["missing"] = float64(missing)
		out.lock(MemoryInUse, size)
	default:
		r.judge(&out, m, md, ask, measured)
	}
	return out
}

// judge tells ready from slow for a model that fits.
func (r Rules) judge(out *Result, m Machine, md Model, ask Ask, measured bool) {
	if left := out.Usable - out.Need; left < r.Tight {
		out.Tight = true
		out.because(Tight, map[string]float64{"left": float64(left)})
	}
	if out.ExpertLayers > 0 {
		out.because(ExpertsInRAM, map[string]float64{"size": float64(out.InRAM)})
	}
	if out.VisionOnCPU {
		out.because(VisionOnCPU, nil)
	}
	limit := r.ReadUsual
	if out.Context > usualContext {
		limit = r.ReadLarge
	}
	if out.ReadSeconds > limit {
		out.Status = Slow
		out.because(ReadingSlow, map[string]float64{"seconds": out.ReadSeconds, "limit": limit})
	}
	if out.OutputTPS > 0 && out.OutputTPS < ask.Comfort {
		out.Status = Slow
		out.because(OutputSlow, map[string]float64{"tokens_per_s": out.OutputTPS, "comfort": ask.Comfort})
	}
	// A processor is taken to be slow until a real run shows that it is fast enough for the job.
	if out.On == OnCPU && !md.Small && (!measured || ask.Comfort == 0) {
		out.Status = Slow
		out.because(RunsOnCPU, nil)
	}
	if out.On == OnCPU && out.Status == Slow {
		out.Lowest = r.lowest(m, md, out.Need, false, false)
	}
}

// place decides which memory holds the model. It does not look at what is free now:
// a card that is only busy stays the right place, and the person is told how much is missing.
func (r Rules) place(m Machine, md Model, ask Ask) Place {
	if md.Small {
		return OnCPU
	}
	if m.Unified || md.CardOnly {
		return OnGPU
	}
	limit, _ := r.usable(m, OnGPU)
	ram, _ := r.usable(m, OnCPU)
	need, _ := r.need(md, OnGPU, Levels[0], false, ask.Measured)
	if _, fits := r.aside(m, md, OnGPU, need, limit, ram); limit > 0 && fits {
		return OnGPU
	}
	return OnCPU
}

// MostAside is the largest number of layers whose experts main memory has room for now.
func (r Rules) MostAside(m Machine, md Model) int {
	if md.ExpertSize <= 0 {
		return 0
	}
	_, ram := r.usable(m, OnCPU)
	return int(min(int64(md.ExpertLayers), ram/md.ExpertSize))
}

// aside says for how many layers the experts have to stay in main memory so that the rest fits on the card, and whether that is enough.
// It leaves a little room on the card, because the estimate is not exact.
func (r Rules) aside(m Machine, md Model, on Place, need, card, ram int64) (layers int, fits bool) {
	if need <= card {
		return 0, true
	}
	if on != OnGPU || m.Unified || md.CardOnly || md.ExpertLayers == 0 || md.ExpertSize <= 0 {
		return 0, false
	}
	n := (need + r.Tight - card + md.ExpertSize - 1) / md.ExpertSize
	n = min(n, int64(md.ExpertLayers), ram/md.ExpertSize)
	return int(n), need-n*md.ExpertSize <= card
}

// usable returns what models may use at most on this machine, and what they may use now. Zero means unknown.
func (r Rules) usable(m Machine, on Place) (limit, now int64) {
	room, keep := m.Device, r.Keep
	switch {
	case on == OnCPU:
		room, keep = m.RAM, r.left(m.RAM.Total)
	case m.Unified:
		// The system's own limit is not enough: on a small Mac it leaves too little for the rest, and it knows nothing of what runs now.
		keep = 0
		if m.RAM.Total > 0 {
			room.Total = min(room.Total, max(1, m.RAM.Total-r.left(m.RAM.Total)))
		}
		if m.RAM.Free > 0 {
			room.Free = m.RAM.Free
		}
	}
	if room.Total <= 0 {
		return 0, 0
	}
	limit = max(1, room.Total-keep) // a tiny memory is known to be too small, which is not the same as unknown
	if room.Free <= 0 {
		return limit, limit
	}
	return limit, max(0, min(limit, room.Free-r.Keep))
}

// need is the memory for the model. A real run at another window or without pictures corrects the estimate; one of exactly this kind replaces it.
func (r Rules) need(md Model, on Place, context int, vision bool, runs []Measured) (bytes int64, exact bool) {
	work := md.Work
	if r.Work > 0 {
		work = r.Work
	}
	sum := func(context int, vision bool) int64 {
		return md.File + md.cache(context) + work + visionPart(md, vision) + visionWork(md, vision)
	}
	bytes = sum(context, vision)
	found := false
	for _, run := range runs {
		if run.Model != md.ID || run.On != on || run.Failed || run.Peak <= 0 {
			continue
		}
		if run.Context == context && run.Vision == vision {
			return run.Peak, true
		}
		if !found {
			found = true
			bytes = run.Peak + sum(context, vision) - sum(run.Context, run.Vision)
		}
	}
	return bytes, false
}

// failedAt returns the smallest window up to this one that already failed: a longer one cannot work either.
func failedAt(md Model, on Place, context int, vision bool, runs []Measured) int {
	at := 0
	for _, run := range runs {
		if run.Model == md.ID && run.On == on && run.Failed && run.Context <= context && (vision || !run.Vision) && (at == 0 || run.Context < at) {
			at = run.Context
		}
	}
	return at
}

// speed fills in the speeds and reports whether the output speed was measured.
func (r Rules) speed(out *Result, m Machine, md Model, ask Ask) (measured bool) {
	out.SpeedEstimated = true
	if md.Fixed {
		return false
	}
	read := 0.0
	for _, run := range ask.Measured {
		if run.Model != md.ID || run.On != out.On || run.Failed {
			continue
		}
		same := run.Context == out.Context
		if run.ReadTPS > 0 && (read == 0 || same) {
			read = run.ReadTPS
		}
		if run.OutputTPS > 0 && (out.OutputTPS == 0 || same) {
			out.OutputTPS, measured = run.OutputTPS, true
			out.SpeedEstimated = !same
		}
	}
	if read > 0 {
		out.ReadSeconds = float64(out.Context) / read
	}
	if bw := m.bandwidth(out.On); !measured && md.perToken() > 0 {
		out.OutputTPS = r.K * bw / md.perToken()
	}
	return measured
}

// lowest looks for the smallest size on sale. need leaves out the picture part when that is on the processor.
func (r Rules) lowest(m Machine, md Model, need int64, visionLeftOut, withRAM bool) *Lowest {
	all := need + visionPart(md, visionLeftOut)
	first := func(sizes []int, own int64, does func(size int64) bool) int {
		for _, s := range sizes {
			switch size := int64(s) * GiB; {
			case size < own:
			case own > 0:
				// A machine sold with 8 GB reports a little less. It was just found too small, so its own size is no advice.
				own = 0
			case does(size):
				return s
			}
		}
		return 0
	}
	card, mac := m.Device.Total, int64(0)
	if m.Unified {
		card, mac = 0, m.RAM.Total
	}
	low := &Lowest{
		GPU: first(r.GPUSizes, card, func(size int64) bool { return size-r.Keep >= need }),
		Mac: first(r.MacSizes, mac, func(size int64) bool { return float64(size)*r.MacShare >= float64(all) && size-r.left(size) >= all }),
	}
	if withRAM {
		low.RAM = first(r.RAMSizes, m.RAM.Total, func(size int64) bool { return size-r.left(size) >= all })
	}
	return low
}
