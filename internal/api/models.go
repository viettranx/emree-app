package api

import (
	"cmp"
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/basalt"
	"localai/internal/brand"
	"localai/internal/catalogue"
	"localai/internal/comfy"
	"localai/internal/cuda"
	"localai/internal/downloads"
	"localai/internal/driver"
	"localai/internal/engines"
	"localai/internal/hardware"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/models"
	"localai/internal/parsers"
	"localai/internal/speak"
	"localai/internal/storage"
	"localai/internal/vcruntime"
)

// EngineState is the event engine.state: what happens to a language model that is being opened or closed.
// The page must tell the person when Reduced is true.
type EngineState struct {
	Model   string `json:"model"`
	Phase   string `json:"phase"` // starting, ready, stopped or failed
	Window  int    `json:"window"`
	Wanted  int    `json:"wanted"`
	CPUOnly bool   `json:"cpu_only"`
	Reduced bool   `json:"reduced"`
	Reason  string `json:"reason"`
}

// openModels connects the list of models, the downloads, the choice for this machine and the engines.
func (c *Core) openModels(ctx context.Context) error {
	list, err := catalogue.Open(ctx, catalogue.Options{
		DB: c.store.DB, Net: c.gate, Keys: catalogue.Keys(), AppVersion: brand.Version,
		AutoCheck: func() bool { return c.settings.Bool("updates.auto_check") },
	})
	if err != nil {
		return err
	}
	c.list = list.List
	// Downloads outlive the call that opened the data, so they get a life of their own.
	life, end := context.WithCancel(context.WithoutCancel(ctx))
	c.downloads = downloads.New(downloads.Options{
		Store: c.store, Net: c.gate, Catalogue: list.List,
		Folder:      func() string { return "" }, // always inside the data folder, so that deleting everything covers it
		OriginFirst: func() bool { return c.settings.String("downloads.source_order") == "hugging_face_first" },
		MinFree:     func() int64 { return int64(c.settings.Int("disk.min_free_gb")) * 1e9 },
		Emit: func(p downloads.Progress) {
			c.emit("download.progress", p)
			c.packMoved(p)
			if p.State == downloads.Done {
				c.hasten()
			}
			if p.State == downloads.Done && c.models.OwnEngine(p.ID) {
				c.trying.Go(func() { c.tryOwnEngine(life) })
			}
		},
	})
	machine, err := hardware.NewChild()
	if err != nil {
		end()
		return err
	}
	c.comfy = comfy.New(c.store, c.downloads)
	c.voice = speak.New(c.store, c.downloads)
	c.pictureKit = &unpacker{core: c, kit: &c.comfy.Kit, models: func() []*catalogue.Model { return c.packs("") }, busy: func() bool { return c.shop.Busy() }, event: "fashion.changed", life: life}
	c.voiceKit = &unpacker{core: c, kit: &c.voice.Kit, models: c.voices, busy: func() bool { return c.reader.Busy() }, event: "speak.changed", life: life}
	c.basalt = basalt.New(c.store, c.downloads.Open, engines.CheckBasalt)
	c.cuda = cuda.New(c.store, c.gate, engines.CheckCUDA)
	if os.Getenv("LOCALAI_ENGINE") != "" {
		c.cuda.Refuse() // a developer chose the engine
	}
	c.hasten = func() { c.trying.Go(func() { c.fetchCUDA(life) }) }
	devices := &engines.Devices{}
	c.models = models.New(models.Options{
		List: list.List, Downloads: c.downloads, Setting: c.settings.String,
		Engine: c.usualEngine,
		Basalt: c.basalt.Binary,
		OnBroken: func(id string) {
			if life.Err() == nil {
				c.trying.Go(func() { c.fallBack(life, id) })
			}
		},
		DB: c.store.DB, Version: brand.Version, SystemReads: parsers.ReadsScans(),
		Probe: func(ctx context.Context) hardware.Profile {
			p := machine.Probe(ctx, hardware.Options{Folder: c.store.Dir, System: storage.MachineFacts()})
			drivers := strconv.FormatBool(c.vc.Missing()) + "|" // the engine answers only with these libraries
			for _, g := range p.GPUs {
				drivers += g.ID + g.Driver + "|"
			}
			for {
				binary := c.usualEngine()
				list, ok := devices.Of(ctx, binary, drivers)
				if ok && binary != c.Engine && !slices.ContainsFunc(list, engines.IsCUDA) {
					c.cuda.Refuse() // the card or its driver is gone; the engine in the package sees what is left
					continue
				}
				if ok {
					p = hardware.WithEngineDevices(p, list)
				}
				return p
			}
		},
	})
	if c.Models == nil {
		c.engines = engines.New(engines.Config{
			Resolve: c.models.Resolve,
			Idle:    func() time.Duration { return time.Duration(c.settings.Int("engine.idle_unload_minutes")) * time.Minute },
			OnState: func(s engines.State) {
				c.models.Engine(s)
				if s.Phase == engines.Failed && s.Reason != "memory" && c.cuda.Path() != "" && !c.models.OwnEngine(s.Model) {
					c.cuda.Refuse() // the next question goes to the engine in the package
					c.log.Fail("engine.cuda_refused")
				}
				c.emit("engine.state", EngineState{s.Model, string(s.Phase), s.Window, s.Wanted, s.CPUOnly, s.Reduced, s.Reason})
			},
			OnSpeed: c.models.Speed,
			Log:     c.log,
		})
		c.openEar()
		c.Models = c.ear
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := c.downloads.Run(life); err != nil && life.Err() == nil {
			c.log.Fail("downloads.stopped")
		}
	}()
	c.fetching = func() { end(); <-done; c.trying.Wait() }
	c.hasten()
	return errors.Join(c.pictureKit.resume(ctx), c.voiceKit.resume(ctx))
}

// usualEngine is the CUDA one where it is there, otherwise the one that came with the app.
func (c *Core) usualEngine() string { return cmp.Or(c.cuda.Path(), c.Engine) }

// fetchCUDA brings the faster engine to a computer with an NVIDIA card. It waits for the first model and lets the downloads of models go first,
// so it runs at the start of the app and after each of them. Until it is there, and where it does not run, the engine in the package does the work.
func (c *Core) fetchCUDA(ctx context.Context) {
	if s := c.cuda.Status(); s.Size == 0 || s.State == cuda.Ready || c.vc.Missing() || os.Getenv("LOCALAI_ENGINE") != "" {
		return
	}
	if here, err := c.downloads.Installed(ctx); err != nil || len(here) == 0 {
		return
	}
	running, err := c.downloads.List(ctx)
	if err != nil || slices.ContainsFunc(running, func(p downloads.Progress) bool { return p.State != downloads.Paused && p.State != downloads.Failed }) {
		return
	}
	if !c.cuda.Suits(c.models.Profile(ctx)) {
		return
	}
	switch err := c.cuda.Fetch(ctx, func(s cuda.Status) { c.emit("cuda.state", s) }); {
	case err == nil:
		c.emit("models.changed", nil)
	case ctx.Err() == nil:
		c.log.Fail("engine.cuda_failed")
	}
}

// tryOwnEngine opens the chat model once after a model with an engine of its own has arrived. If that engine does not run here,
// the person finds out now and not with the first question.
func (c *Core) tryOwnEngine(ctx context.Context) {
	if _, release, err := c.Models.Use(ctx, llm.Chat); err == nil {
		release()
	}
}

// fallBack fetches the usual form of a model whose own engine does not run here, when nothing else can answer.
func (c *Core) fallBack(ctx context.Context, id string) {
	if ctx.Err() != nil {
		return
	}
	c.log.Fail("engine.own_failed", logging.ID("model", id))
	usual := c.models.Ordinary(ctx, id)
	if usual != "" && c.models.Chosen(ctx, llm.Chat) == "" {
		if err := c.downloads.Start(ctx, usual); err != nil && ctx.Err() == nil {
			c.log.Fail("engine.no_fallback", logging.ID("model", usual))
		}
	}
	c.emit("models.changed", nil)
}

func (c *Core) endImport() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noImport = true
	if c.stopImport != nil {
		c.stopImport()
	}
}

// beginImport lets one import run at a time, and none once endImport was called: copying takes minutes, and nothing may wait for it.
func (c *Core) beginImport(stop func()) (done func(), err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.noImport || c.stopImport != nil {
		return nil, errImporting
	}
	c.stopImport = stop
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.stopImport = nil
	}, nil
}

// allowImport undoes endImport when the app goes on after all.
func (c *Core) allowImport() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noImport = false
}

// ModelsService lists the models for this machine, fetches them and lets the person choose.
type ModelsService struct {
	core  *Core
	meter *hardware.Meter
}

func NewModelsService(c *Core) *ModelsService {
	return &ModelsService{c, hardware.NewMeter(storage.MachineFacts())}
}

// GetLoad says how busy the machine is now.
func (s *ModelsService) GetLoad() Result[hardware.Load] {
	return with(s.core, "GetLoad", func() (hardware.Load, error) { return s.meter.Read(), nil })
}

func (s *ModelsService) GetModels(ctx context.Context) Result[models.View] {
	return with(s.core, "GetModels", func() (models.View, error) { return s.core.models.View(ctx) })
}

// Download starts to fetch a model. Progress comes as the event download.progress.
func (s *ModelsService) Download(ctx context.Context, id string) Result[bool] {
	return s.do("Download", func() error {
		if err := s.core.mayFetch(id); err != nil {
			return err
		}
		return s.core.downloads.Start(ctx, id)
	})
}

func (s *ModelsService) Pause(ctx context.Context, id string) Result[bool] {
	return s.do("Pause", func() error { return s.core.downloads.Pause(ctx, id) })
}

// Resume goes on with a paused download, or tries a failed one again.
func (s *ModelsService) Resume(ctx context.Context, id string) Result[bool] {
	return s.do("Resume", func() error {
		if err := s.core.mayFetch(id); err != nil {
			return err
		}
		return s.core.downloads.Resume(ctx, id)
	})
}

// Cancel gives a download up and removes its unfinished files.
func (s *ModelsService) Cancel(ctx context.Context, id string) Result[bool] {
	return s.do("Cancel", func() error {
		u, m := s.core.packOf(id)
		if err := s.core.downloads.Cancel(ctx, id); err != nil || m == nil {
			return err
		}
		return u.remove(ctx, m) // the files that were complete are of no use alone
	})
}

// Remove deletes an installed model. It is refused while the model is answering.
func (s *ModelsService) Remove(ctx context.Context, id string) Result[bool] {
	return s.do("Remove", func() error {
		if u, m := s.core.packOf(id); m != nil {
			return u.remove(ctx, m)
		}
		if s.core.engines != nil && !(s.core.engines.Unload(id) && s.core.ear.Unload(id)) {
			return errInUse
		}
		if err := s.core.downloads.Remove(ctx, id); err != nil || !s.core.models.OwnEngine(id) {
			return err
		}
		return s.core.basalt.Remove()
	})
}

// UseFor picks the model for a role, "chat" or "translate". An empty id lets the app choose again.
func (s *ModelsService) UseFor(ctx context.Context, role string, id string) Result[bool] {
	return s.do("UseFor", func() error {
		if id == "" {
			id = "auto"
		} else if err := s.core.models.CanUse(ctx, llm.Role(role), id); err != nil {
			return err
		}
		return s.core.settings.Set(ctx, "models."+role, []byte(strconv.Quote(strings.ToValidUTF8(id, ""))))
	})
}

// PickAndImport asks for a folder or USB stick and copies the models in it that the app knows. Data is nil when the person cancelled.
func (s *ModelsService) PickAndImport(ctx context.Context) Result[*downloads.Imported] {
	path, err := s.core.pick(lang.T("Chọn thư mục có mô hình"))
	return with(s.core, "PickAndImport", func() (*downloads.Imported, error) {
		if err != nil || path == "" {
			return nil, err
		}
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		done, err := s.core.beginImport(stop)
		if err != nil {
			return nil, err
		}
		defer done()
		got, err := s.core.downloads.ImportFolder(ctx, path)
		return &got, err
	})
}

func (s *ModelsService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}

// DriverService installs the driver of an NVIDIA card where the system has a tool for it.
type DriverService struct{ core *Core }

func NewDriverService(c *Core) *DriverService { return &DriverService{c} }

// Status needs to know whether a card waits for its driver.
func (s *DriverService) Status(ctx context.Context, waiting bool) Result[driver.Status] {
	return with(s.core, "Status", func() (driver.Status, error) { return s.core.driver.Status(ctx, waiting), nil })
}

// Install answers when it is done, which takes minutes. It holds nothing of the app meanwhile, so that the app can be closed.
func (s *DriverService) Install() Result[bool] {
	if r := with(s.core, "Install", func() (bool, error) { return true, nil }); !r.OK {
		return r
	}
	err := s.core.driver.Install()
	return with(s.core, "Install", func() (bool, error) { return err == nil, err })
}

// Engine says how far the faster engine for NVIDIA cards is. Event: cuda.state while it is fetched, and once at the end.
func (s *DriverService) Engine() Result[cuda.Status] {
	return with(s.core, "Engine", func() (cuda.Status, error) { return s.core.cuda.Status(), nil })
}

// FetchEngine tries again to get it and does not wait for the end.
func (s *DriverService) FetchEngine() Result[bool] {
	return with(s.core, "FetchEngine", func() (bool, error) { s.core.hasten(); return true, nil })
}

func (s *DriverService) Reboot() Result[bool] {
	return with(s.core, "Reboot", func() (bool, error) { err := s.core.driver.Reboot(); return err == nil, err })
}

// VCService installs the Visual C++ libraries that the engines need on Windows.
// Event: vc.state while the installer is fetched, and once when it starts.
type VCService struct{ core *Core }

func NewVCService(c *Core) *VCService { return &VCService{c} }

func (s *VCService) Status() Result[vcruntime.Status] {
	return with(s.core, "Status", func() (vcruntime.Status, error) { return s.core.vc.Status(), nil })
}

// Install answers when it is done. Like that of a driver, the installer holds nothing of the app meanwhile.
func (s *VCService) Install(ctx context.Context) Result[bool] {
	tell := func(now vcruntime.Status) { s.core.emit("vc.state", now) }
	r := with(s.core, "Install", func() (bool, error) {
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		ready, err := s.core.vc.Fetch(ctx, tell)
		if ready {
			tell(s.core.vc.Status())
		}
		return ready, err
	})
	if !r.OK || !r.Data {
		return r
	}
	err := s.core.vc.Run()
	return with(s.core, "Install", func() (bool, error) { return err == nil, err })
}
