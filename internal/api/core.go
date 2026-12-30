package api

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"localai/internal/basalt"
	"localai/internal/bots"
	"localai/internal/brand"
	"localai/internal/catalogue"
	"localai/internal/clock"
	"localai/internal/comfy"
	"localai/internal/cuda"
	"localai/internal/downloads"
	"localai/internal/driver"
	"localai/internal/engines"
	"localai/internal/fashion"
	"localai/internal/ffmpeg"
	"localai/internal/files"
	"localai/internal/flow"
	"localai/internal/flow/assist"
	"localai/internal/knowledge"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/models"
	"localai/internal/netgate"
	"localai/internal/reports"
	"localai/internal/scheduler"
	"localai/internal/settings"
	"localai/internal/speak"
	"localai/internal/storage"
	"localai/internal/update"
	"localai/internal/vcruntime"
	"localai/internal/web"
	"localai/internal/workflows/chat"
	"localai/internal/workflows/dictate"
	"localai/internal/workflows/transcribe"
	"localai/internal/workflows/translate"
)

// System is what the services need from the desktop.
type System interface {
	PickFolder(title string) (string, error)
	PickFile(title, kind, endings string) (string, error)
	PickFiles(title, kind, endings string) ([]string, error)
	OpenFile(path string) error
	OpenPage(address string) error
	SetStartAtLogin(on bool) error
	StartsAtLogin() (bool, error)
	Emit(name string, data any)
	// Swap replaces the app with the one in an archive and starts it again. The app quits by it.
	Swap(ctx context.Context, archive string) error
	Quit()
}

// quitDelay lets the page get the answer before the window goes away.
const quitDelay = time.Second

// Core holds the open modules. When the data cannot be opened, the page is told why.
type Core struct {
	System System
	// Engine is the full path of llama-server. Set it before Open.
	Engine string
	// SpeechEngine is the folder of the engine for recordings. Set it before Open.
	SpeechEngine string
	// OnLanguage runs once the language of the app is known, and after each change. It may be nil. Set it before Open.
	OnLanguage func()
	// Models replaces the source of language models. Leave it empty to use the installed ones with Engine.
	Models llm.Source

	home string // the data folder

	// use is held for reading by every call that touches the data, and for writing while the data is deleted.
	use sync.RWMutex

	mu         sync.Mutex
	why        error             // see problem
	stopImport func()            // ends an import in progress; it may be nil
	noImport   bool              // the app is closing or the data is being deleted
	picked     map[string]string // files chosen in the dialog, by a random token; the page never gets the paths
	dropped    map[string]string // the same for the last file that was dropped on the window
	waiting    []waiting         // files for a chat message that is not sent yet

	log      *logging.Log
	store    *storage.Store
	settings *settings.Settings
	files    *files.Files
	gate     *netgate.Gate
	web      *web.Web
	ffmpeg   *ffmpeg.Tool
	vc       *vcruntime.Tool
	driver   *driver.Installer
	update   *update.Updater
	basalt   *basalt.Kit
	cuda     *cuda.Kit
	comfy    *comfy.Kit
	list     func() *catalogue.List
	chat     *chat.Chat
	bots     *bots.Bots
	library  *knowledge.Library
	desk     *translate.Desk
	sounds   *transcribe.Desk
	shop     *fashion.Desk
	voice    *speak.Kit
	reader   *speak.Desk
	flows    *flow.Engine
	nodes    *flow.Registry
	assist   *assist.Assistant
	reports  *reports.Desk
	behind   *llm.Behind       // keeps workflows from holding up the person
	heavy    *scheduler.Slot   // shared by everything that keeps a model busy in the background
	breath   *scheduler.Breath // the same, for its rests

	engines   *engines.Manager
	ear       *dictate.Ear // hears for a chat model that cannot
	models    *models.Hub
	downloads *downloads.Manager
	// listening ends when speech must no longer be worked on.
	listening context.Context
	hushAll   context.CancelFunc

	fetching             func()         // ends the downloads and waits for them
	hasten               func()         // fetches the faster engine for an NVIDIA card in the background, when it is time for that
	trying               sync.WaitGroup // first runs of a model with an engine of its own, and unpacking
	pictureKit, voiceKit *unpacker
}

// New prepares the services. home replaces the usual data folder when it is not empty. Nothing is read or written before Open.
func New(home string) *Core {
	c := &Core{home: home, driver: driver.New(), why: errNotReady, heavy: scheduler.NewSlot()}
	c.breath = &scheduler.Breath{On: func() bool { return c.settings.Bool("power.cool_runs") }}
	c.listening, c.hushAll = context.WithCancel(context.Background())
	return c
}

// WindowDir is the folder for the files of the window, or empty when there is no place for data.
func (c *Core) WindowDir() string {
	home := c.home
	if home == "" {
		var err error
		if home, err = storage.DefaultDir(); err != nil {
			return ""
		}
	}
	if abs, err := filepath.Abs(home); err == nil {
		return storage.WindowDir(abs)
	}
	return ""
}

// Deleted says whether the person deleted all data.
func (c *Core) Deleted() bool { return errors.Is(c.problem(), errDeleted) }

// Open opens the data. Call it only after the check that no other copy of the app is running, because it may change the database.
// It always leaves a usable Core: when the data cannot be opened, the page is told why.
func (c *Core) Open(ctx context.Context) { c.setProblem(c.open(ctx)) }

// problem says why the data cannot be used, or nil.
func (c *Core) problem() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.why
}

func (c *Core) setProblem(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.why = err
}

func (c *Core) open(ctx context.Context) error {
	if c.home == "" {
		home, err := storage.DefaultDir()
		if err != nil {
			return err
		}
		c.home = home
	}
	dir := c.home
	if left, err := storage.FinishErase(dir); err != nil || len(left.Failed) > 0 {
		return errors.Join(errUnfinished, err)
	}
	store, err := storage.Open(ctx, dir)
	if err != nil {
		return err
	}
	c.store = store
	if c.log, err = logging.Open(filepath.Join(dir, "logs")); err != nil {
		return err
	}
	if c.settings, err = settings.Load(ctx, store.DB); err != nil {
		return err
	}
	c.files = files.New(store.DB, store.Dir)
	c.gate = netgate.New(store.DB, func() bool { return c.settings.Bool("network.offline_mode") }, netgate.Known)
	c.web = web.New(store.DB, c.gate, func() string { return c.settings.String("web.source") }, brand.Current.ID)
	c.ffmpeg = ffmpeg.New(store, c.gate)
	c.vc = vcruntime.New(store, c.gate)
	speak := func(key string) {
		if key != "app.language" {
			return
		}
		lang.Set(c.settings.String(key))
		if c.OnLanguage != nil {
			c.OnLanguage()
		}
	}
	speak("app.language")
	c.settings.OnChange(speak)
	clock.Set(c.settings.String("app.timezone"))
	c.settings.OnChange(func(key string) {
		if key == "app.timezone" {
			clock.Set(c.settings.String(key))
		}
	})
	c.settings.OnChange(func(key string) { c.emit("settings.changed", map[string]string{"key": key}) })
	if err := c.openModels(ctx); err != nil {
		return err
	}
	if err := c.openTranslations(ctx); err != nil {
		return err
	}
	if err := c.openTranscripts(ctx); err != nil {
		return err
	}
	if err := c.openFashion(ctx); err != nil {
		return err
	}
	if err := c.openReader(ctx); err != nil {
		return err
	}
	if err := c.openWorkflows(ctx); err != nil {
		return err
	}
	if err := c.openKnowledge(); err != nil {
		return err
	}
	if c.bots, err = bots.New(ctx, store.DB); err != nil {
		return err
	}
	if c.chat, err = chat.New(ctx, store.DB, c.first(), c.whoAnswers, c.emit); err != nil {
		return err
	}
	if err := c.openUpdate(); err != nil {
		return err
	}
	c.log.Info("app.opened")
	return nil
}

// Close releases everything. It is safe after a failed Open.
func (c *Core) Close() {
	c.endImport()
	c.hushAll()
	c.use.Lock()
	defer c.use.Unlock()
	c.release()
}

func (c *Core) release() {
	if c.chat != nil {
		c.chat.Close() // stores the answer in progress, so it goes before the database
	}
	if c.assist != nil {
		c.assist.Close()
	}
	if c.flows != nil {
		c.flows.Close() // uses everything below
	}
	if c.reports != nil {
		c.reports.Close()
	}
	if c.shop != nil {
		c.shop.Close()
	}
	if c.reader != nil {
		c.reader.Close() // listens with the recordings below
	}
	if c.sounds != nil {
		c.sounds.Close()
	}
	if c.desk != nil {
		c.desk.Close()
	}
	if c.ear != nil {
		c.ear.Close()
	}
	if c.engines != nil {
		c.engines.Close()
	}
	if c.fetching != nil {
		c.fetching()
	}
	if c.log != nil {
		c.log.Info("app.closed")
		_ = c.log.Close()
	}
	if c.store != nil {
		_ = c.store.Close()
	}
}

// Recheck tells the page to look at the granted folders again.
func (c *Core) Recheck() {
	if c.problem() == nil {
		c.emit("grants.changed", nil)
	}
}

func (c *Core) quitSoon() { time.AfterFunc(quitDelay, c.System.Quit) }

// pick asks for a folder. It runs outside the calls that hold the data, because the dialog may stay open for long.
func (c *Core) pick(title string) (string, error) {
	if c.problem() != nil {
		return "", nil // the call that follows says why
	}
	return c.System.PickFolder(title)
}

func (c *Core) emit(name string, data any) {
	if checkEvent(name, data) != nil {
		c.log.Fail("event.too_large")
		return
	}
	if c.System != nil {
		c.System.Emit(name, data)
	}
}

// with runs f only when the data is open. While data is deleted it answers at once instead of waiting.
func with[T any](c *Core, call string, f func() (T, error)) Result[T] {
	if !c.use.TryRLock() {
		var none T
		return answer(nil, call, none, errBusy)
	}
	defer c.use.RUnlock()
	return run(c, call, f)
}

// alone runs f after the calls in progress have ended, and keeps new ones out.
func alone[T any](c *Core, call string, f func() (T, error)) Result[T] {
	c.use.Lock()
	defer c.use.Unlock()
	return run(c, call, f)
}

func run[T any](c *Core, call string, f func() (T, error)) Result[T] {
	if p := c.problem(); p != nil {
		if !errors.Is(p, errDeleted) {
			p = errNotReady
		}
		var none T
		return answer(c.log, call, none, p)
	}
	v, err := f()
	return answer(c.log, call, v, err)
}
