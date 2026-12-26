package fit

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
)

func gib(n float64) int64 { return int64(n * GiB) }
func gb(n float64) int64  { return int64(n * GB) }

// Sizes, context memory and scores are the ones of the engines report.
var (
	qwen4b = Model{ID: "qwen-4b-q4", Family: "qwen-4b", Precision: 4, Rank: 617, File: gb(3.03), Vision: gib(0.34), CachePer16k: gib(0.5), Work: gib(0.6)}
	lion9b = Model{ID: "lion-9b-q4", Family: "lion-9b", Precision: 4, Rank: 681, File: gb(5.78), Vision: gib(0.86), CachePer16k: gib(0.5), Work: gib(0.6)}
	// The context memory of this one was never published; this is what makes the report's total of 14.6 GiB.
	gemma26b = Model{ID: "gemma-26b-q4", Family: "gemma-26b", Precision: 4, Rank: 750, File: gb(14.43), CachePer16k: gib(0.56), Work: gib(0.6)}
	lion27b  = Model{ID: "lion-27b-q4", Family: "lion-27b", Precision: 4, Rank: 762, File: gb(16.81), CachePer16k: gib(1), Work: gib(0.6)}
	all      = []Model{lion9b, qwen4b, lion27b, gemma26b}
)

func level(m Model, precision int, size float64) Model {
	m.ID, m.Precision, m.File, m.Gain = m.Family+"-q"+string(rune('0'+precision)), precision, gb(size), true
	return m
}

func card(size float64) Machine {
	return Machine{Device: Room{Total: gib(size)}, RAM: Room{Total: gib(16)}}
}

// A Mac's limit is estimated with the share in the report.
func mac(size float64) Machine {
	return Machine{Device: Room{Total: gib(size * 0.65)}, Unified: true, RAM: Room{Total: gib(size)}}
}

func noCard(size float64) Machine { return Machine{RAM: Room{Total: gib(size)}} }

func codes(r Result) string {
	var out []string
	for _, x := range r.Reasons {
		out = append(out, x.Code)
	}
	return strings.Join(out, ",")
}

func TestNeedMatchesTheReport(t *testing.T) {
	for _, c := range []struct {
		m       Model
		context int
		want    float64
	}{
		{qwen4b, 16, 3.9}, {qwen4b, 128, 7.4}, {lion9b, 16, 6.5}, {lion9b, 64, 8.0}, {lion27b, 16, 17.3}, {lion27b, 64, 20.3}, {gemma26b, 16, 14.6},
	} {
		got := float64(DefaultRules().Check(card(48), c.m, c.context<<10, Ask{}).Need) / GiB
		if math.Abs(got-c.want) > 0.06 {
			t.Errorf("%s at %dk needs %.2f, want %.1f", c.m.ID, c.context, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	busy := card(8)
	busy.Device.Free = gib(6)
	short := lion9b
	short.ContextMax = 32 << 10
	fast := []Measured{{Model: lion9b.ID, On: OnGPU, Context: 16 << 10, ReadTPS: 1000, OutputTPS: 35}}
	for name, c := range map[string]struct {
		m       Machine
		md      Model
		context int
		ask     Ask
		status  Status
		codes   string
		lowest  Lowest
	}{
		"8 GB card":                          {card(8), lion9b, 16, Ask{}, Ready, "", Lowest{}},
		"8 GB card, pictures":                {card(8), lion9b, 16, Ask{Vision: true}, Ready, VisionOnCPU, Lowest{}},
		"12 GB card, pictures":               {card(12), lion9b, 16, Ask{Vision: true}, Ready, "", Lowest{}},
		"8 GB card, 64k":                     {card(8), lion9b, 64, Ask{}, Locked, MemoryTooSmall, Lowest{GPU: 12, Mac: 16}},
		"8 GB card, 128k":                    {card(8), lion9b, 128, Ask{}, Locked, MemoryTooSmall, Lowest{GPU: 12, Mac: 16}},
		"24 GB card, large model, 128k":      {card(24), lion27b, 128, Ask{}, Locked, MemoryTooSmall, Lowest{GPU: 32, Mac: 48}},
		"24 GB card, large model, 64k":       {card(24), lion27b, 64, Ask{}, Ready, "", Lowest{}},
		"other programs hold the card":       {busy, lion9b, 16, Ask{}, Locked, MemoryInUse, Lowest{}},
		"16 GB Mac, pictures":                {mac(16), lion9b, 16, Ask{Vision: true}, Ready, "", Lowest{}},
		"16 GB Mac, large model":             {mac(16), gemma26b, 16, Ask{}, Locked, MemoryTooSmall, Lowest{GPU: 16, Mac: 24}},
		"16 GB card, barely":                 {card(15.8), gemma26b, 16, Ask{}, Ready, Tight, Lowest{}},
		"no card":                            {noCard(8.1), qwen4b, 16, Ask{}, Slow, Tight + "," + RunsOnCPU, Lowest{GPU: 6, Mac: 8}},
		"no card, pictures":                  {noCard(7.8), qwen4b, 16, Ask{Vision: true}, Locked, MemoryTooSmall, Lowest{GPU: 6, Mac: 16, RAM: 16}},
		"card too small, main memory enough": {card(4), qwen4b, 16, Ask{}, Slow, RunsOnCPU, Lowest{GPU: 6, Mac: 8}},
		"over the model's limit":             {card(24), short, 64, Ask{}, Locked, ContextTooLong, Lowest{}},
		"nothing known":                      {Machine{}, lion9b, 16, Ask{}, Locked, MemoryUnknown, Lowest{}},
		"16k may read for two minutes":       {card(24), lion9b, 16, Ask{Measured: fast}, Ready, "", Lowest{}},
		"32k may not":                        {card(24), lion9b, 32, Ask{Measured: fast}, Slow, ReadingSlow, Lowest{}},
		"slower than comfortable":            {card(24), lion9b, 16, Ask{Measured: fast, Comfort: 40}, Slow, OutputSlow, Lowest{}},
		"failed at a smaller window":         {card(24), lion9b, 64, Ask{Measured: []Measured{{Model: lion9b.ID, On: OnGPU, Context: 32 << 10, Failed: true}}}, Locked, TrialFailed, Lowest{}},
	} {
		got := DefaultRules().Check(c.m, c.md, c.context<<10, c.ask)
		var low Lowest
		if got.Lowest != nil {
			low = *got.Lowest
		}
		if got.Status != c.status || codes(got) != c.codes || low != c.lowest || !got.MemoryEstimated {
			t.Errorf("%s: %s %q %+v", name, got.Status, codes(got), low)
		}
	}
	if got := DefaultRules().Check(busy, lion9b, 16<<10, Ask{}); math.Abs(got.Reasons[0].Values["missing"]/GiB-1.5) > 0.06 {
		t.Error("missing memory:", got.Reasons)
	}
}

func TestLargestWindowIsShownOnlyWhereItFitsAndNeverTakenAlone(t *testing.T) {
	r := DefaultRules()
	if got := r.Windows(card(8), lion9b, Ask{}); len(got) != 4 || got[2].Status != Ready || got[3].Status != Locked {
		t.Errorf("%+v", got)
	}
	big := card(48)
	if got := r.Windows(big, lion9b, Ask{}); len(got) != 5 || got[4].Status != Ready {
		t.Errorf("%+v", got)
	}
	run := Ask{Measured: []Measured{{Model: lion9b.ID, On: OnGPU, Context: 16 << 10, ReadTPS: 50_000}}}
	if got := r.AutoContext(big, lion9b, run); got.Context != 64<<10 {
		t.Error(got.Context)
	}
}

func TestAutoContext(t *testing.T) {
	r := DefaultRules()
	read := func(tps float64) Ask {
		return Ask{Measured: []Measured{{Model: lion9b.ID, On: OnGPU, Context: 16 << 10, ReadTPS: tps}}}
	}
	with := func(free float64) Machine {
		m := card(12)
		m.Device.Free = gib(free)
		return m
	}
	for name, c := range map[string]struct {
		m    Machine
		ask  Ask
		want int
	}{
		"reading speed unknown": {with(12), Ask{}, 16},
		"fast":                  {with(12), read(5000), 64},
		"64k would be slow":     {with(12), read(1500), 32},
		"64k would be tight":    {with(9.2), read(5000), 32},
		"less is free":          {with(7.6), read(5000), 16},
		"16k does not fit":      {with(7.3), read(5000), 8},
	} {
		if got := r.AutoContext(c.m, lion9b, c.ask); got.Context != c.want<<10 || got.Status != Ready {
			t.Errorf("%s: %d %s", name, got.Context>>10, got.Status)
		}
	}
}

func TestChoose(t *testing.T) {
	q6, q8 := level(lion9b, 6, 7.56), level(lion9b, 8, 9.79)
	levels := []Model{q8, lion9b, q6}
	noGain := q8
	noGain.Gain = false
	run := func(comfort float64) Ask {
		return Ask{Comfort: comfort, Measured: []Measured{{Model: lion9b.ID, On: OnGPU, Context: 16 << 10, OutputTPS: 30}}}
	}
	for name, c := range map[string]struct {
		m      Machine
		models []Model
		ask    Ask
		want   string
		status Status
	}{
		"16 GB Mac":                             {mac(16), all, Ask{}, lion9b.ID, Ready},
		"24 GB Mac":                             {mac(24), all, Ask{}, gemma26b.ID, Ready},
		"8 GB card":                             {card(8), all, Ask{}, lion9b.ID, Ready},
		"24 GB card":                            {card(24), all, Ask{}, lion27b.ID, Ready},
		"no card":                               {noCard(16), all, Ask{}, qwen4b.ID, Slow},
		"weak machine":                          {noCard(4), all, Ask{}, qwen4b.ID, Locked},
		"larger model before higher level":      {card(24), append(slices.Clone(levels), lion27b), run(0), lion27b.ID, Ready},
		"higher level with room":                {card(16), levels, run(10), q8.ID, Ready},
		"highest level too slow":                {card(16), levels, run(20), q6.ID, Ready},
		"no room to spare":                      {card(10), levels, run(10), lion9b.ID, Ready},
		"speed not measured":                    {card(16), levels, Ask{}, lion9b.ID, Ready},
		"higher level is no better in our test": {card(16), []Model{lion9b, noGain}, run(10), lion9b.ID, Ready},
	} {
		got, ok := DefaultRules().Choose(c.m, c.models, c.ask)
		if !ok || got.Model != c.want || got.Status != c.status {
			t.Errorf("%s: %s %s", name, got.Model, got.Status)
		}
	}
	if _, ok := DefaultRules().Choose(card(8), nil, Ask{}); ok {
		t.Error("something was chosen from nothing")
	}
}

func TestRealRunsReplaceEstimates(t *testing.T) {
	r, m := DefaultRules(), card(8)
	m.DeviceBandwidth = 272 * GB
	// The RTX 4060 test in the report: 7.1 GB at 8k and 33 to 37 tokens per second.
	run := Measured{Model: lion9b.ID, On: OnGPU, Context: 8 << 10, Peak: gb(7.1), OutputTPS: 35, ReadTPS: 1000}
	before := r.Check(m, lion9b, 8<<10, Ask{})
	if !before.MemoryEstimated || !before.SpeedEstimated || math.Abs(before.OutputTPS-28.2) > 0.1 {
		t.Errorf("%+v", before)
	}
	exact := r.Check(m, lion9b, 8<<10, Ask{Measured: []Measured{run}})
	if exact.MemoryEstimated || exact.SpeedEstimated || exact.Need != run.Peak || exact.OutputTPS != 35 {
		t.Errorf("%+v", exact)
	}
	next := r.Check(m, lion9b, 16<<10, Ask{Measured: []Measured{run}})
	if !next.MemoryEstimated || !next.SpeedEstimated || next.Need != run.Peak+gib(0.25) {
		t.Errorf("%+v", next)
	}
	c := r.Calibrate(m, lion9b, run)
	if c.K < 0.7 || c.K > 0.8 || c.Check(m, qwen4b, 8<<10, Ask{}).Need <= r.Check(m, qwen4b, 8<<10, Ask{}).Need {
		t.Errorf("%+v", c)
	}
}

func TestResultForThePage(t *testing.T) {
	b, err := json.Marshal(DefaultRules().Check(card(8), lion9b, 16<<10, Ask{}))
	if err != nil || !strings.Contains(string(b), `"reasons":[]`) || strings.Contains(string(b), "lowest") {
		t.Fatal(string(b), err)
	}
}

func TestSharedMemoryLeavesRoomForTheRest(t *testing.T) {
	r := DefaultRules()
	for size, left := range map[float64]float64{8: 4, 16: 4, 24: 4, 36: 6, 48: 8, 128: 8} {
		// The system would allow nearly everything here.
		m := Machine{Device: Room{Total: gib(size * 0.95)}, Unified: true, RAM: Room{Total: gib(size)}}
		if limit, _ := r.usable(m, OnGPU); limit != gib(size-left) {
			t.Errorf("Mac with %v GB: %v GiB for models", size, float64(limit)/GiB)
		}
		if limit, _ := r.usable(noCard(size), OnCPU); limit != gib(size-left) {
			t.Errorf("PC with %v GB: %v GiB for models", size, float64(limit)/GiB)
		}
	}
	// A stricter limit of the system counts, and so does what other programs hold now.
	m := Machine{Device: Room{Total: gib(37), Free: gib(20)}, Unified: true, RAM: Room{Total: gib(48), Free: gib(20)}}
	if limit, now := r.usable(m, OnGPU); limit != gib(37) || now != gib(19) {
		t.Error(limit, now)
	}
}

func TestAModelForTheCardIsNeverPutOnTheProcessor(t *testing.T) {
	md := Model{ID: "reader", File: 1 * GiB, Work: 19 * GiB / 10, Fixed: true, CardOnly: true}
	r := DefaultRules()
	for card, want := range map[int64]Status{0: Locked, 2: Locked, 4: Ready} {
		got := r.AutoContext(Machine{Device: Room{Total: card * GiB}, RAM: Room{Total: 64 * GiB}}, md, Ask{})
		if got.Status != want || got.On != OnGPU {
			t.Errorf("%d GB: %+v", card, got)
		}
		if card == 0 && (got.Lowest == nil || got.Lowest.GPU != 4 || got.Lowest.RAM != 0) {
			t.Errorf("%d GB names %+v", card, got.Lowest)
		}
	}
}

func TestExpertsMoveToMainMemory(t *testing.T) {
	r := DefaultRules()
	moe := gemma26b
	moe.Vision, moe.ExpertLayers, moe.ExpertSize = gib(1.1), 30, gib(0.39)
	pc := func(card, ram float64) Machine {
		return Machine{Device: Room{Total: gib(card)}, RAM: Room{Total: gib(ram)}}
	}
	busy := pc(12, 32)
	busy.Device.Free = gib(7)
	full := pc(12, 32)
	full.RAM.Free = gib(3)
	for name, c := range map[string]struct {
		m      Machine
		vision bool
		status Status
		on     Place
		layers int
	}{
		"all of it fits":            {pc(24, 32), true, Ready, OnGPU, 0},
		"12 GB card":                {pc(12, 32), false, Ready, OnGPU, 11},
		"pictures stay on the card": {pc(12, 32), true, Ready, OnGPU, 14},
		"the card is partly in use": {busy, false, Ready, OnGPU, 24},
		"main memory is in use":     {full, false, Locked, OnGPU, 11},
		"too little main memory":    {pc(12, 6), false, Locked, OnCPU, 0},
		"tiny card":                 {pc(3, 32), false, Slow, OnCPU, 0},
		"shared memory":             {mac(16), false, Locked, OnGPU, 0},
	} {
		got := r.Check(c.m, moe, 16<<10, Ask{Vision: c.vision})
		if got.Status != c.status || got.On != c.on || got.ExpertLayers != c.layers || got.InRAM != int64(c.layers)*moe.ExpertSize || got.VisionOnCPU {
			t.Errorf("%s: %+v", name, got)
		}
		if got.Status == Ready && got.Need > got.Usable {
			t.Errorf("%s: more than the card has: %+v", name, got)
		}
		if name == "main memory is in use" && (codes(got) != MemoryInUse || got.Reasons[0].Values["missing"] <= 0) {
			t.Errorf("%s: %+v", name, got.Reasons)
		}
	}
	// Reading pictures needs a larger work area, talking does not have to pay for it.
	eyes := moe
	eyes.VisionWork = 1 * GiB
	talk, look := r.Check(pc(12, 32), eyes, 16<<10, Ask{}), r.Check(pc(12, 32), eyes, 16<<10, Ask{Vision: true})
	if talk.ExpertLayers != 11 || look.ExpertLayers != 16 {
		t.Error(talk.ExpertLayers, look.ExpertLayers)
	}
	// A model that fits whole goes first, a better one with a part in main memory comes before a slow one.
	if got, _ := r.Choose(pc(12, 32), []Model{lion9b, moe}, Ask{}); got.Model != lion9b.ID {
		t.Error(got.Model)
	}
	slow := lion27b
	if got, _ := r.Choose(pc(12, 32), []Model{slow, moe}, Ask{}); got.Model != moe.ID {
		t.Error(got.Model)
	}
}
