// Package catalogue keeps the signed list of models and engine packs. Nothing outside this list is ever downloaded or imported.
package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const (
	schema = 1
	// MaxSize is the largest list that is read.
	MaxSize = 2 << 20
)

var (
	// ErrInvalid means the list breaks a rule of its own format.
	ErrInvalid = errors.New("the catalogue is not valid")
	// ErrAppTooOld means the list is meant for a newer version of the app. The list in use stays.
	ErrAppTooOld = errors.New("the catalogue needs a newer app")
)

// Status says how a model may be offered.
type Status string

const (
	Default     Status = "default"     // may be recommended
	Listed      Status = "listed"      // can be chosen, never recommended
	Provisional Status = "provisional" // can be chosen, marked as not measured by us
	Withdrawn   Status = "withdrawn"   // hidden; stays usable where it is installed
)

// List is the whole catalogue.
type List struct {
	Schema        int      `json:"schema"`
	Serial        int64    `json:"serial"`
	Published     string   `json:"published"`
	MinAppVersion string   `json:"min_app_version"`
	Engines       []Engine `json:"engines"`
	Models        []Model  `json:"models"`
}

// Engine is a pack with an inference engine.
type Engine struct {
	ID       string   `json:"id"`
	Version  string   `json:"version"`
	Kind     string   `json:"kind"`
	Files    []File   `json:"files"`
	Requires Requires `json:"requires"`
	Licence  string   `json:"licence"`
}

// Requires is what an engine pack needs from the machine.
type Requires struct {
	OS        string `json:"os,omitempty"`
	MinOS     string `json:"min_os,omitempty"` // such as 14.0
	Arch      string `json:"arch,omitempty"`
	GPUVendor string `json:"gpu_vendor,omitempty"`
	MinDriver string `json:"min_driver,omitempty"`
}

// Model is one model at one compression level.
type Model struct {
	ID     string `json:"id"`
	NameVI string `json:"name_vi"`
	// Family is the same for all compression levels of a model.
	Family string   `json:"family"`
	Quant  string   `json:"quant"`
	Roles  []string `json:"roles"`
	// Starter models for chatting are offered at the first start. For their kind of work they are also suggested before the others.
	Starter   bool    `json:"starter,omitempty"`
	Files     []File  `json:"files"`
	Memory    Memory  `json:"memory"`
	Context   Context `json:"context"`
	Quality   Quality `json:"quality"`
	Licence   Licence `json:"licence"`
	MinEngine string  `json:"min_engine"`
	// Engine is the ID of the engine pack that this model needs instead of the engine of the app. Parse puts the files of the pack before its own.
	Engine string `json:"engine,omitempty"`
	Status Status `json:"status"`
	// Unverified names the parts that still lack a real figure or check: files, memory or licence.
	Unverified []string `json:"unverified"`
}

// File is one file of a model or pack. Part says what it is for: main, vision, text_encoder and so on.
// A table is a part of a language model that the engine reads from the disk, so it does not count as memory.
type File struct {
	Name     string   `json:"name"`
	Part     string   `json:"part"`
	URL      string   `json:"url"`
	Mirrors  []string `json:"mirrors,omitempty"`
	Revision string   `json:"revision"`
	Size     int64    `json:"size"`
	SHA256   string   `json:"sha256"`
}

// Memory holds the figures the fit rule needs, in GiB. PeakGiB replaces the others for models that are not language models.
type Memory struct {
	FileGiB float64 `json:"file_gib,omitempty"`
	// DeviceGiB is set when the engine does not hold the whole file in the memory of the card. It is what the card has to hold at least.
	DeviceGiB   float64 `json:"device_gib,omitempty"`
	KVGiBPer16K float64 `json:"kv_gib_per_16k,omitempty"`
	WorkGiB     float64 `json:"work_gib,omitempty"`
	PeakGiB     float64 `json:"peak_gib,omitempty"`
	// VisionWorkGiB is what the work area grows by when pictures are read, because a whole picture is read at once.
	VisionWorkGiB float64 `json:"vision_work_gib,omitempty"`
	// Models made of experts can keep those of some layers in main memory. ExpertGiB is what the card is spared for each of the ExpertLayers.
	ExpertLayers int     `json:"expert_layers,omitempty"`
	ExpertGiB    float64 `json:"expert_gib,omitempty"`
	// Processor is set for a small model that is made for the processor and fast there. It never goes to the card.
	Processor bool `json:"processor,omitempty"`
	// Basis says where the figures come from: measured by us, published by others or calculated.
	Basis string `json:"basis,omitempty"`
}

// Context is a number of tokens.
type Context struct {
	Default int `json:"default"`
	Max     int `json:"max"`
}

// Quality is what our own test set says about the model.
type Quality struct {
	Tier    int    `json:"tier"`
	LabelVI string `json:"label_vi"`
	Gate    string `json:"gate"` // not_run, passed or failed
	GateRun string `json:"gate_run"`
}

// Licence records the check that a model may be used commercially.
type Licence struct {
	SPDX           string  `json:"spdx"`
	URL            string  `json:"url"`
	ReadFrom       string  `json:"read_from"` // the exact file and revision that was read
	NoticeFile     string  `json:"notice_file"`
	CommercialUse  bool    `json:"commercial_use"`
	Territory      string  `json:"territory"`
	Attribution    string  `json:"attribution"`
	OutputTerms    string  `json:"output_terms"`
	RevenueLimit   string  `json:"revenue_limit"`
	CheckedBy      string  `json:"checked_by"`
	CheckedOn      string  `json:"checked_on"`
	PaidLicenceRef *string `json:"paid_licence_ref"`
}

// Parse reads a list strictly: an unknown field or a broken rule refuses the whole list. app is the version of this program.
func Parse(data []byte, app string) (*List, error) {
	if len(data) > MaxSize {
		return nil, invalid("too large")
	}
	// Read first and loosely, because a list for a newer app may have fields this one does not know.
	var head struct {
		Schema        int    `json:"schema"`
		MinAppVersion string `json:"min_app_version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, invalid("not JSON")
	}
	need, ok := version(head.MinAppVersion)
	if !ok || strings.ContainsAny(head.MinAppVersion, "-+") || head.Schema < 1 {
		return nil, invalid("schema or min_app_version")
	}
	have, ok := version(app)
	if !ok || head.Schema > schema || slices.Compare(have[:], need[:]) < 0 {
		return nil, ErrAppTooOld
	}
	var l List
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&l); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, invalid("text after the end")
	}
	if err := l.check(); err != nil {
		return nil, err
	}
	if err := l.joinEngines(); err != nil {
		return nil, err
	}
	return &l, nil
}

// version reads 1.2.3. The fourth number puts 1.2.3-beta before 1.2.3.
func version(s string) (v [4]int, ok bool) {
	s, _, _ = strings.Cut(s, "+")
	s, _, pre := strings.Cut(s, "-")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return v, false
		}
		v[i] = int(n)
	}
	if !pre {
		v[3] = 1
	}
	return v, true
}

// Downloadable reports whether every figure and the licence of the model are known and it has not been withdrawn.
func (m *Model) Downloadable() bool {
	return m.Status != Withdrawn && len(m.Unverified) == 0 && len(m.Files) > 0 && m.Licence.allowed() &&
		!slices.ContainsFunc(m.Files, func(f File) bool { return !f.complete() })
}

// Size is the number of bytes of all files.
func (m *Model) Size() int64 {
	n := int64(0)
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

// File returns the file with this name, or nil.
func (m *Model) File(name string) *File {
	if i := slices.IndexFunc(m.Files, func(f File) bool { return f.Name == name }); i >= 0 {
		return &m.Files[i]
	}
	return nil
}

// Find returns the model with this id, or nil.
func (l *List) Find(id string) *Model {
	if i := slices.IndexFunc(l.Models, func(m Model) bool { return m.ID == id }); i >= 0 {
		return &l.Models[i]
	}
	return nil
}

// Engine returns an engine pack, or nil.
func (l *List) Engine(id string) *Engine {
	if i := slices.IndexFunc(l.Engines, func(e Engine) bool { return e.ID == id }); i >= 0 {
		return &l.Engines[i]
	}
	return nil
}

// joinEngines makes an engine pack part of every model that needs it, so that both are fetched, counted and checked as one.
func (l *List) joinEngines() error {
	for i := range l.Models {
		m := &l.Models[i]
		if m.Engine == "" {
			continue
		}
		e := l.Engine(m.Engine)
		if e == nil {
			return invalid("model %s: engine", m.ID)
		}
		m.Files = append(slices.Clone(e.Files), m.Files...)
		if err := checkFiles(m.ID, m.Files, false); err != nil {
			return err
		}
	}
	return nil
}
