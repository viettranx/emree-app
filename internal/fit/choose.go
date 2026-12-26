package fit

import (
	"cmp"
	"slices"
)

// Windows checks every context window, for the list the person chooses from.
// Windows that do not fit stay in the list as Locked, except the largest, which is shown only where it fits.
func (r Rules) Windows(m Machine, md Model, ask Ask) []Result {
	out := []Result{}
	for _, context := range Levels {
		if res := r.Check(m, md, context, ask); res.Status != Locked || context <= maxAutoContext {
			out = append(out, res)
		}
	}
	return out
}

// AutoContext picks the window: the usual one when it fits, a larger one only when nothing gets worse, the smallest when the usual one does not fit.
func (r Rules) AutoContext(m Machine, md Model, ask Ask) Result {
	best := r.Check(m, md, usualContext, ask)
	if best.Status == Locked {
		return r.Check(m, md, Levels[0], ask)
	}
	for _, context := range Levels {
		if context <= usualContext || context > maxAutoContext {
			continue
		}
		res := r.Check(m, md, context, ask)
		// The reading speed must be known: without it nobody can say that the window is not slow.
		if res.Status != Ready || res.Tight || res.ReadSeconds == 0 || res.VisionOnCPU && !best.VisionOnCPU || res.ExpertLayers > best.ExpertLayers {
			break
		}
		best = res
	}
	return best
}

// Choose picks a model, its window and its compression level, in this order: the best model at its lowest level, then the window,
// then a higher level if there is room to spare. So a larger model wins over a more precise smaller one.
// The result is Locked when nothing runs here; it then stands for the lightest model. ok is false only for an empty list.
func (r Rules) Choose(m Machine, models []Model, ask Ask) (res Result, ok bool) {
	var best Model
	for i, md := range models {
		if slices.ContainsFunc(models[:i], func(o Model) bool { return o.Family == md.Family && o.Precision <= md.Precision }) ||
			slices.ContainsFunc(models[i+1:], func(o Model) bool { return o.Family == md.Family && o.Precision < md.Precision }) {
			continue
		}
		if got := r.AutoContext(m, md, ask); !ok || better(got, md, res, best) {
			res, best, ok = got, md, true
		}
	}
	if res.Status != Ready {
		return res, ok
	}
	return r.raise(m, models, best, res, ask), true
}

// Ease orders results by how easily the machine runs the model: whole where it belongs, with a part in main memory, slowly, not at all.
func (r Result) Ease() int {
	switch {
	case r.Status == Locked:
		return 0
	case r.Status == Slow:
		return 1
	case r.ExpertLayers > 0:
		return 2
	}
	return 3
}

// better prefers what runs well, and among those the best model. Where everything is slow or locked, the lightest one helps most.
func better(a Result, am Model, b Result, bm Model) bool {
	if c := cmp.Compare(a.Ease(), b.Ease()); c != 0 {
		return c > 0
	}
	if a.Status == Ready {
		return am.Rank > bm.Rank
	}
	return a.Need < b.Need
}

// raise looks for a higher compression level of the chosen model that keeps the window and the speed.
func (r Rules) raise(m Machine, models []Model, base Model, res Result, ask Ask) Result {
	i := slices.IndexFunc(ask.Measured, func(run Measured) bool {
		return run.Model == base.ID && run.On == res.On && !run.Failed && run.OutputTPS > 0
	})
	if i < 0 {
		return res // the speed has to be measured first
	}
	best := base
	for _, md := range models {
		if md.Family != base.Family || md.Precision <= best.Precision || !md.Gain {
			continue
		}
		// The speed falls with the size of what is read for each token. The run is added last, so one of this very level counts more.
		run := ask.Measured[i]
		run.Model, run.Peak, run.Context = md.ID, 0, 0
		run.OutputTPS *= base.perToken() / md.perToken()
		with := ask
		if !slices.ContainsFunc(ask.Measured, func(o Measured) bool { return o.Model == md.ID && o.On == res.On && !o.Failed && o.OutputTPS > 0 }) {
			with.Measured = append(slices.Clone(ask.Measured), run)
		}
		got := r.Check(m, md, res.Context, with)
		if got.Status == Ready && got.VisionOnCPU == res.VisionOnCPU && got.ExpertLayers <= res.ExpertLayers && got.Usable-got.Need >= r.SpareFor {
			best, res = md, got
		}
	}
	return res
}
