// Package fit calculates whether a model runs on a machine, and how well. It only calculates: every figure comes from the caller.
package fit

const (
	GB  = 1_000_000_000 // files are sold and listed in GB
	GiB = 1 << 30       // memory is counted in GiB, also where people say GB
)

// Levels are the context windows a person can choose, in tokens.
var Levels = []int{8 << 10, 16 << 10, 32 << 10, 64 << 10, 128 << 10}

const (
	usualContext   = 16 << 10
	maxAutoContext = 64 << 10 // the largest window is only taken by hand: it costs memory all the time and facts in it get lost more easily
)

// Status says how a model runs.
type Status string

const (
	Ready  Status = "ready"
	Slow   Status = "slow"
	Locked Status = "locked"
)

// Place is where the model itself is held.
type Place string

const (
	OnGPU Place = "gpu"
	OnCPU Place = "cpu"
)

// Codes of a Reason, with the names of their values. Sizes are in bytes.
const (
	MemoryTooSmall = "memory_too_small"         // need, usable: this machine can never do it
	MemoryInUse    = "memory_in_use"            // need, usable, missing: it would work if other programs were closed
	MemoryUnknown  = "memory_unknown"           // need
	ContextTooLong = "context_over_model_limit" // limit, in tokens
	TrialFailed    = "trial_failed"             // context at which it failed
	Tight          = "tight"                    // left
	ReadingSlow    = "reading_slow"             // seconds, limit
	OutputSlow     = "output_slow"              // tokens_per_s, comfort
	RunsOnCPU      = "runs_on_cpu"
	VisionOnCPU    = "vision_on_cpu"
	ExpertsInRAM   = "experts_in_ram" // size
)

// Reason explains a result. The page turns it into a sentence.
type Reason struct {
	Code   string             `json:"code"`
	Values map[string]float64 `json:"values,omitempty"`
}

// Room is an amount of memory in bytes. Free is what is free now; zero means unknown, and then only Total counts.
// To judge a model that takes the place of a loaded one, add the memory of the loaded one to Free.
type Room struct{ Total, Free int64 }

// Machine is what the rule needs to know. An unknown bandwidth is zero.
type Machine struct {
	// Device is the memory of the graphics card. Unified means that it is part of the RAM, as on a Mac or an NVIDIA RTX Spark: Device.Total is then the limit the system recommends.
	Device          Room
	Unified         bool
	DeviceBandwidth float64 // bytes per second
	RAM             Room
	RAMBandwidth    float64
}

// Model holds the figures of one catalogue entry. Each compression level of a model is an entry of its own.
type Model struct {
	ID        string
	Family    string // the same for all compression levels of one model
	Precision int    // bits; more is closer to the original
	Rank      int    // quality of the family in our tests; more is better
	// Gain is set when our tests found this level better than the lowest one. Without it the level is only taken by hand.
	Gain bool

	File, Vision int64 // bytes; Vision is the extra file for reading pictures
	CachePer16k  int64 // memory of the context for 16k tokens
	Work         int64 // work area of the engine
	VisionWork   int64 // what the work area grows by when pictures are read, wherever the picture part is
	ReadPerToken int64 // bytes read for one token; zero means the whole file, which is wrong for models that use only some experts
	ContextMax   int   // tokens; zero means no limit is known
	Fixed        bool  // not a language model: it has no window, and nothing is known of its speed
	CardOnly     bool  // never runs on the processor
	Small        bool  // made for the processor and fast there
	// A model made of experts uses few of them for each token, so those of some layers can stay in main memory next to a card that is too small for all.
	ExpertLayers int
	ExpertSize   int64 // bytes the card is spared for each such layer
}

func (m Model) cache(context int) int64 { return m.CachePer16k * int64(context) / (16 << 10) }

func (m Model) perToken() float64 {
	if m.ReadPerToken > 0 {
		return float64(m.ReadPerToken)
	}
	return float64(m.File)
}

// Measured is one real run on this machine. The caller leaves out runs with another card, driver or engine version.
type Measured struct {
	Model     string // ID
	On        Place
	Context   int
	Vision    bool // the vision file was in the same memory
	Failed    bool // did not start or ran out of memory
	Peak      int64
	ReadTPS   float64 // tokens per second
	OutputTPS float64
}

// Rules are the limits. Take DefaultRules and change what has to differ.
type Rules struct {
	Keep int64 // stays free on the device, and in main memory next to everything that runs now
	// Of memory that the system and other programs share with the models, a sixth stays theirs, within these bounds.
	ShareLeast, ShareMost int64
	K                     float64 // share of the bandwidth that turns into speed
	Work                  int64   // work area measured on this machine; zero uses the model's figure
	Tight                 int64   // less than this left is tight
	SpareFor              int64   // must be left for a higher compression level to be taken automatically
	// Reading a full window may take this many seconds, up to the usual window and above it.
	ReadUsual, ReadLarge float64
	MacShare             float64 // share of a Mac's memory that models may use, to name a machine that would do
	// Sizes on sale in GiB, ascending, to name a machine that would do.
	GPUSizes, MacSizes, RAMSizes []int
}

// DefaultRules are the figures of the design. They are starting values until machines have been measured.
func DefaultRules() Rules {
	return Rules{
		Keep: 1 * GiB, ShareLeast: 4 * GiB, ShareMost: 8 * GiB, K: 0.6,
		Tight: 4 * GiB / 10, SpareFor: 15 * GB / 10, ReadUsual: 120, ReadLarge: 30,
		MacShare: 0.65,
		GPUSizes: []int{4, 6, 8, 12, 16, 24, 32, 48},
		MacSizes: []int{8, 16, 24, 32, 48, 64, 96, 128},
		RAMSizes: []int{8, 16, 24, 32, 48, 64, 96, 128},
	}
}

// left is what stays for the system and other programs on a machine with this much shared memory.
func (r Rules) left(total int64) int64 { return min(max(total/6, r.ShareLeast), r.ShareMost) }

// Calibrate returns rules corrected by one real run, to be used for all models on this machine.
func (r Rules) Calibrate(m Machine, md Model, got Measured) Rules {
	if got.Failed {
		return r
	}
	if work := got.Peak - (md.File + md.cache(got.Context) + visionPart(md, got.Vision) + visionWork(md, got.Vision)); got.Peak > 0 && work > 0 {
		r.Work = work
	}
	if bw := m.bandwidth(got.On); bw > 0 && got.OutputTPS > 0 {
		r.K = got.OutputTPS * md.perToken() / bw
	}
	return r
}

func (m Machine) bandwidth(on Place) float64 {
	if on == OnCPU {
		return m.RAMBandwidth
	}
	return m.DeviceBandwidth
}

func visionWork(md Model, with bool) int64 {
	if with {
		return md.VisionWork
	}
	return 0
}

func visionPart(md Model, with bool) int64 {
	if with {
		return md.Vision
	}
	return 0
}
