package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bundled "localai/catalogue"
	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/engines"
	"localai/internal/fit"
	"localai/internal/hardware"
	"localai/internal/llm"
	"localai/internal/settings"
	"localai/internal/storage"
)

const gib = fit.GiB

func entry(id, role string, tier int, fileGiB float64) catalogue.Model {
	sum := sha256.Sum256([]byte(id))
	md := catalogue.Model{ID: id, Family: id, NameVI: id, Quant: "Q4_K_M", Roles: []string{role}, Status: catalogue.Provisional}
	md.Files = []catalogue.File{{Name: id + ".gguf", Part: "main", Size: int64(len(id)), SHA256: hex.EncodeToString(sum[:])}}
	f := &md.Files[0]
	f.URL, f.Revision = "https://example.test/r1/"+f.Name, "r1"
	md.Licence = catalogue.Licence{SPDX: "MIT", ReadFrom: "test", CheckedBy: "test", CheckedOn: "2026-01-01", CommercialUse: true}
	md.Quality.Tier, md.Context.Max = tier, 128<<10
	md.Memory.KVGiBPer16K, md.Memory.WorkGiB = 0.5, fileGiB // the test file is tiny, so its weight goes here
	return md
}

type world struct {
	*Hub
	list     *catalogue.List
	settings map[string]string
	free     int64
	dir      string
	t        *testing.T
}

// mac is a hub on a 16 GB Mac on which other programs leave w.free.
func mac(t *testing.T, list ...catalogue.Model) *world {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	known, err := settings.Load(t.Context(), st.DB)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{list: &catalogue.List{Models: list}, settings: map[string]string{}, free: 12 * gib, dir: t.TempDir(), t: t}
	engine := filepath.Join(w.dir, "llama-server")
	if err := os.WriteFile(engine, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	w.Hub = New(Options{
		DB: st.DB, Version: "1",
		List:      func() *catalogue.List { return w.list },
		Downloads: downloads.New(downloads.Options{Store: st, Catalogue: func() *catalogue.List { return w.list }, Folder: func() string { return "" }, MinFree: func() int64 { return 0 }, OriginFirst: func() bool { return false }, Emit: func(downloads.Progress) {}}),
		Setting: func(k string) string {
			usual := known.String(k) // panics, as in the app, when there is no such setting
			if v, ok := w.settings[k]; ok {
				return v
			}
			return usual
		},
		Engine: func() string { return engine },
		Probe: func(context.Context) hardware.Profile {
			return hardware.Profile{RAM: hardware.Memory{Total: 16 * gib, Free: w.free}, GPU: "m",
				GPUs: []hardware.GPU{{ID: "m", Vendor: "apple", Name: "Apple M4", Kind: hardware.Unified, Memory: hardware.Memory{Total: 16 * gib, Free: w.free}, Limit: 11 * gib}}}
		},
	})
	return w
}

func (w *world) install(ids ...string) {
	w.t.Helper()
	from := w.t.TempDir()
	for _, id := range ids {
		if err := os.WriteFile(filepath.Join(from, id), []byte(id), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
	if got, err := w.o.Downloads.ImportFolder(w.t.Context(), from); err != nil || len(got.Models) != len(ids) {
		w.t.Fatal(got, err)
	}
}

func (w *world) opens(role llm.Role) engines.Launch {
	w.t.Helper()
	l, err := w.Resolve(w.t.Context(), role)
	if err != nil {
		w.t.Fatal(err)
	}
	return l
}

func TestWhichModelIsOpened(t *testing.T) {
	w := mac(t, entry("small", "chat", 1, 3), entry("good", "chat", 2, 6), entry("huge", "chat", 3, 17), entry("words", "translate", 2, 5))
	if _, err := w.Resolve(t.Context(), llm.Translate); !errors.Is(err, llm.ErrNoModel) {
		t.Fatal(err)
	}
	w.install("small", "good", "huge")
	if got := w.opens(llm.Chat); got.Model != "good" || got.Window != 16<<10 || got.Layers != engines.AllLayers {
		t.Fatalf("%+v", got)
	}
	if got := w.opens(llm.Translate); got.Model != "good" {
		t.Fatalf("without a translation model it opened %+v", got)
	}
	w.install("words")
	if got := w.opens(llm.Translate); got.Model != "words" {
		t.Fatalf("%+v", got)
	}
	w.list.Find("good").Roles = []string{"chat", "translate"}
	if got := w.opens(llm.Translate); got.Model != "good" {
		t.Fatalf("the model of the chat can translate, but it opened %+v", got)
	}
	w.settings["models.translate"] = "words"
	if got := w.opens(llm.Translate); got.Model != "words" {
		t.Fatalf("the person's choice was ignored: %+v", got)
	}
	delete(w.settings, "models.translate")
	w.settings["models.chat"] = "small"
	if got := w.opens(llm.Chat); got.Model != "small" {
		t.Fatalf("the person's choice was ignored: %+v", got)
	}
	for ask, want := range map[string]string{"good": "good", "words": "small", "gone": "small"} { // words is not for chats
		if got, err := w.Resolve(llm.Prefer(t.Context(), ask), llm.Chat); err != nil || got.Model != want {
			t.Fatalf("an assistant asked for %s and got %+v %v", ask, got, err)
		}
	}
	w.settings["models.chat"] = "huge"
	if _, err := w.Resolve(t.Context(), llm.Chat); !errors.Is(err, llm.ErrNoMemory) {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(w.dir, "llama-server")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Resolve(t.Context(), llm.Chat); !errors.Is(err, llm.ErrNoEngine) {
		t.Fatal(err)
	}
}

func TestALoadedModelIsNotOpenedAgainBecauseItFillsTheMemory(t *testing.T) {
	w := mac(t, entry("good", "chat", 2, 6))
	w.install("good")
	first := w.opens(llm.Chat)
	w.Engine(engines.State{Model: "good", Phase: engines.Ready, Window: 16 << 10, Wanted: 16 << 10})
	w.free = 3 * gib
	if again := w.opens(llm.Chat); again != first {
		t.Fatalf("%+v became %+v", first, again)
	}
	// Another level is a real change, and the memory of the loaded model counts as free for it.
	w.settings["engine.context_tokens"] = "8k"
	small := w.opens(llm.Chat)
	if small.Window != 8<<10 {
		t.Fatalf("%+v", small)
	}
	w.Engine(engines.State{Model: "good", Phase: engines.Stopped, Window: 16 << 10, Wanted: 16 << 10}) // the old engine leaves
	if again := w.opens(llm.Chat); again != small {
		t.Fatalf("%+v became %+v", small, again)
	}
}

func TestView(t *testing.T) {
	blocked := entry("blocked", "chat", 2, 5)
	blocked.Unverified = []string{"memory"}
	w := mac(t, entry("small", "chat", 1, 3), entry("good", "chat", 2, 6), blocked, entry("words", "translate", 2, 5), entry("ears", "speech", 2, 1))
	w.install("small")
	v, err := w.View(t.Context())
	if err != nil || len(v.Models) != 5 || !v.EngineReady || v.Machine.GPU != "Apple M4" || !v.Machine.Unified {
		t.Fatalf("%+v %v", v, err)
	}
	small, good := v.Models[0], v.Models[1]
	if !small.Installed || len(small.UsedFor) != 2 || len(small.BestFor) != 0 || good.Installed {
		t.Fatalf("%+v\n%+v", small, good)
	}
	if ears := v.Models[4]; len(ears.BestFor) != 1 || ears.BestFor[0] != "speech" || len(ears.UsedFor) != 0 {
		t.Fatalf("%+v", ears)
	}
	if v.Models[2].Offered {
		t.Fatal("an entry without checked figures is offered")
	}
	if w.CanUse(t.Context(), llm.Chat, "small") != nil || w.CanUse(t.Context(), llm.Chat, "good") == nil || w.CanUse(t.Context(), llm.Translate, "small") == nil {
		t.Fatal("a model can be picked that cannot be used")
	}
}

func TestStartersAreSuggestedFirst(t *testing.T) {
	gemma, big := entry("gemma", "chat", 1, 4), entry("gemma-big", "chat", 3, 17)
	gemma.Starter, big.Starter = true, true
	suggested := func(list ...catalogue.Model) string {
		v, err := mac(t, list...).View(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, md := range v.Models {
			if len(md.BestFor) > 0 {
				return md.ID
			}
		}
		return ""
	}
	if got := suggested(entry("other", "chat", 2, 6), big, gemma); got != "gemma" {
		t.Fatal(got)
	}
	// No starter runs here, so another model is better than none.
	if got := suggested(entry("other", "chat", 2, 6), big); got != "other" {
		t.Fatal(got)
	}
}

// Qwen4 is offered at the first start too, but what the app suggests there is always a Gemma.
func TestTheSuggestionOfTheRealList(t *testing.T) {
	list, err := catalogue.Parse(bundled.List, "999999.0.0")
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{List: func() *catalogue.List { return list }})
	for _, ram := range []int64{8, 16, 24, 32, 48, 128} {
		machines := []fit.Machine{{Unified: true, Device: fit.Room{Total: ram * gib * 3 / 4}, RAM: fit.Room{Total: ram * gib}}}
		for _, card := range []int64{0, 6, 8, 12, 16, 20, 24, 32, 96} {
			machines = append(machines, fit.Machine{Device: fit.Room{Total: card * gib}, RAM: fit.Room{Total: ram * gib}})
		}
		for _, m := range machines {
			for _, role := range []llm.Role{llm.Chat, llm.Translate} {
				if id := h.best(m, role); !strings.HasPrefix(id, "gemma-") {
					t.Errorf("%s: %q on %+v", role, id, m)
				}
			}
		}
	}
}

func TestTheWindowGrowsOnceTheSpeedIsKnown(t *testing.T) {
	w := mac(t, entry("good", "chat", 2, 5))
	w.install("good")
	last := 16 << 10
	// open ends the engine that was opened last and opens it again.
	open := func() int {
		w.Engine(engines.State{Model: "good", Phase: engines.Stopped, Window: last, Wanted: last})
		last = w.opens(llm.Chat).Window
		return last
	}
	if got := open(); got != 16<<10 {
		t.Fatal(got)
	}
	w.Speed(engines.Speed{Model: "good", Window: 16 << 10, Read: 3000, Write: 40})
	if got := open(); got != 64<<10 {
		t.Fatal(got)
	}
	// Two levels do not fit after all, so the next start tries neither again.
	step := engines.State{Model: "good", Phase: engines.Starting, Window: 64 << 10, Wanted: 64 << 10}
	w.Engine(step)
	step.Window, step.Reduced, step.Reason = 32<<10, true, "memory"
	w.Engine(step)
	step.Window = 16 << 10
	w.Engine(step)
	step.Phase = engines.Ready
	w.Engine(step)
	if got := open(); got != 16<<10 {
		t.Fatal(got)
	}
	w.o.Version = "2" // another engine: nothing is known
	if got := open(); got != 16<<10 {
		t.Fatal(got)
	}
}

func TestNoModelThatHearsOrSees(t *testing.T) {
	w := mac(t, entry("words", "chat", 2, 5))
	w.install("words")
	for role, want := range map[llm.Role]error{llm.Hear: llm.ErrNoEar, llm.Look: llm.ErrNoLook} {
		if _, err := w.Resolve(t.Context(), role); !errors.Is(err, want) {
			t.Error(role, err)
		}
	}
}

func TestTheLightestSpeechModelHearsForTheChat(t *testing.T) {
	w := mac(t, entry("words", "chat", 2, 5), entry("best", "speech", 3, 3), entry("small", "speech", 1, 1))
	w.install("words", "best", "small")
	if l, err := w.Ear(t.Context()); l.Model != "small" || err != nil {
		t.Error(l, err)
	}
	if l, err := w.Listener(t.Context()); l.Model != "best" || err != nil {
		t.Error("recordings", l, err)
	}
	ears := entry("ears", "chat", 1, 2)
	ears.Roles = append(ears.Roles, "audio")
	w.list.Models = append(w.list.Models, ears)
	w.install("ears")
	if l, err := w.Ear(t.Context()); l.Model != "" || err != nil {
		t.Error("a model of the chat hears", l, err)
	}
}

func TestTheSmallModelForTheProcessorHearsForTheChat(t *testing.T) {
	tiny := entry("tiny", "speech", 1, 0.5)
	tiny.Memory.Processor = true
	ears := entry("ears", "chat", 1, 2)
	ears.Roles = append(ears.Roles, "audio")
	w := mac(t, ears, tiny, entry("best", "speech", 2, 3))
	w.install("ears", "tiny", "best")
	if l, err := w.Ear(t.Context()); l.Model != "tiny" || !l.CPU || err != nil {
		t.Error("the chat", l, err)
	}
	if l, err := w.Listener(t.Context()); l.Model != "best" || err != nil {
		t.Error("recordings", l, err)
	}
	w = mac(t, tiny, entry("best", "speech", 2, 3))
	w.install("tiny", "best")
	w.o.Probe = func(context.Context) hardware.Profile {
		return hardware.Profile{RAM: hardware.Memory{Total: 16 * gib, Free: 10 * gib}}
	}
	if l, err := w.Listener(t.Context()); l.Model != "tiny" || err != nil {
		t.Error("recordings without a card", l, err)
	}
}

func TestTheTableOfAModelStaysOnTheDisk(t *testing.T) {
	big := entry("big", "chat", 3, 6)
	big.Files = append(big.Files, entry("rows", "chat", 1, 1).Files...)
	big.Files[1].Part = "table"
	if got := figures(big).File; got != big.Files[0].Size {
		t.Fatal("the table counts as memory", got)
	}
	w := mac(t, big)
	from := t.TempDir()
	put := func(name string) {
		if err := os.WriteFile(filepath.Join(from, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := w.o.Downloads.ImportFolder(t.Context(), from); err != nil {
			t.Fatal(err)
		}
	}
	put("big")
	if _, err := w.Resolve(t.Context(), llm.Chat); !errors.Is(err, llm.ErrNoModel) {
		t.Fatal("opened without its table", err)
	}
	put("rows")
	if l := w.opens(llm.Chat); filepath.Base(l.File) != "big.gguf" || filepath.Base(l.Table) != "rows.gguf" {
		t.Fatalf("%+v", l)
	}
}

func TestExpertsGoToMainMemoryOnASmallCard(t *testing.T) {
	big := entry("big", "chat", 3, 14)
	big.Memory.ExpertLayers, big.Memory.ExpertGiB = 30, 0.4
	w := mac(t, big)
	card := hardware.Memory{Total: 12 * gib, Free: 11 * gib}
	w.o.Probe = func(context.Context) hardware.Profile {
		return hardware.Profile{OS: hardware.OS{System: "linux"}, Arch: "amd64", RAM: hardware.Memory{Total: 32 * gib, Free: 24 * gib}, GPU: "g",
			GPUs: []hardware.GPU{{ID: "g", Vendor: hardware.NVIDIA, Name: "NVIDIA GeForce RTX 5070", Driver: "620.1", Kind: hardware.Discrete, Memory: card, Engine: []string{"CUDA0"}}}}
	}
	w.install("big")
	l := w.opens(llm.Chat)
	if l.Experts != 13 || l.MaxExperts != 30 || l.Layers != engines.AllLayers || l.Window != 16<<10 {
		t.Fatalf("%+v", l)
	}
	w.Engine(engines.State{Model: "big", Phase: engines.Ready, Wanted: l.Window, Window: l.Window, Experts: 19, Reason: "memory"})
	card.Free = 2 * gib // the model itself holds the rest
	if again := w.opens(llm.Chat); again != l {
		t.Fatalf("it would be opened again: %+v", again)
	}
	w.Engine(engines.State{Model: "big", Phase: engines.Stopped, Wanted: l.Window, Window: l.Window, Experts: 19})
	card.Free = 11 * gib
	if l := w.opens(llm.Chat); l.Experts != 19 {
		t.Fatalf("it would run out of memory once more: %+v", l)
	}
}

func TestTheUsualFormFitsTheMachine(t *testing.T) {
	fast, large, small, tiny := entry("fast", "chat", 3, 6), entry("large", "chat", 3, 17), entry("small", "chat", 3, 6), entry("tiny", "chat", 3, 3)
	fast.Engine = "pack"
	large.Family, small.Family, tiny.Family = "fast", "fast", "fast"
	w := mac(t, fast, large, small, tiny)
	if got := w.Ordinary(t.Context(), "fast"); got != "small" {
		t.Error("not the first that runs well", got)
	}
	w.list.Models = []catalogue.Model{fast, large}
	if got := w.Ordinary(t.Context(), "fast"); got != "large" {
		t.Error("nothing to go back to", got)
	}
}

func TestAPictureOpensTheModelWithItsPicturePart(t *testing.T) {
	eyes := entry("eyes", "chat", 2, 5)
	eyes.Roles = append(eyes.Roles, "vision")
	part := entry("look", "chat", 1, 1).Files[0]
	part.Part = "vision"
	eyes.Files = append(eyes.Files, part)
	w := mac(t, eyes, entry("words", "chat", 3, 6))
	w.install("words")
	if _, err := w.Resolve(t.Context(), llm.Look); !errors.Is(err, llm.ErrNoLook) {
		t.Fatal(err)
	}
	from := t.TempDir()
	for _, f := range []string{"eyes", "look"} {
		if err := os.WriteFile(filepath.Join(from, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.o.Downloads.ImportFolder(t.Context(), from); err != nil {
		t.Fatal(err)
	}
	if got := w.opens(llm.Look); got.Model != "eyes" || got.Vision == "" {
		t.Fatalf("the model of the chat reads no pictures, so another one has to: %+v", got)
	}
	w.settings["models.chat"] = "eyes"
	look := w.opens(llm.Look)
	if got := w.opens(llm.Chat); got != look {
		t.Fatalf("it would be opened again without pictures: %+v", got)
	}
}

func TestListener(t *testing.T) {
	ears := entry("ears", "speech", 2, 1)
	ears.Memory = catalogue.Memory{PeakGiB: 2.5, Basis: "published"}
	w := mac(t, entry("small", "chat", 1, 3), ears)
	w.install("small")
	if _, err := w.Listener(t.Context()); !errors.Is(err, llm.ErrNoModel) {
		t.Fatal("a chat model was taken for recordings", err)
	}
	w.install("ears")
	got, err := w.Listener(t.Context())
	if err != nil || got.Model != "ears" || got.File == "" || got.CPU || got.Need != int64(2.5*fit.GiB) {
		t.Fatalf("%+v %v", got, err)
	}
	other := entry("ears-b", "speech", 1, 1)
	w.list.Models = append(w.list.Models, other)
	w.install("ears-b")
	if got, err := w.Listener(llm.Prefer(t.Context(), "ears-b")); err != nil || got.Model != "ears-b" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := w.Listener(llm.Prefer(t.Context(), "small")); err != nil || got.Model == "small" {
		t.Fatalf("a chat model was taken for recordings: %+v %v", got, err)
	}
	if got := w.Chosen(t.Context(), llm.Chat); got != "small" {
		t.Error(got)
	}
	if got := w.Chosen(t.Context(), llm.Look); got != "" {
		t.Error(got)
	}
}

func TestACardWithoutADriverIsNamed(t *testing.T) {
	p := hardware.WithEngineDevices(hardware.Profile{GPUs: []hardware.GPU{{ID: "a", Vendor: hardware.NVIDIA, Kind: hardware.Discrete}, {ID: "b", Vendor: hardware.AMD, Kind: hardware.Integrated}}}, nil)
	if got := summary(p); got.Unused != "card NVIDIA" || got.Vendor != hardware.NVIDIA || got.GPU != "" {
		t.Errorf("%+v", got)
	}
}

func TestAModelWithItsOwnEngine(t *testing.T) {
	usual, fast := entry("usual", "chat", 2, 6), entry("fast", "chat", 2, 6)
	usual.Roles, fast.Roles = []string{"chat", "vision"}, []string{"chat", "vision"}
	fast.Family, fast.Engine = usual.Family, "pack"
	usual.Files = append(usual.Files, entry("eyes", "chat", 1, 1).Files...)
	usual.Files[1].Part = "vision"
	w := mac(t, usual, fast)
	w.list.Engines = []catalogue.Engine{{ID: "pack", Kind: "basalt", Requires: catalogue.Requires{OS: "linux", Arch: "amd64", MinDriver: "580"}}}
	view := func() (names []string) {
		v, err := w.View(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, md := range v.Models {
			names = append(names, md.ID)
			if md.ID == "fast" && len(md.BestFor) > 0 {
				t.Error("it is only an offer")
			}
		}
		return names
	}
	if got := view(); len(got) != 1 {
		t.Fatal("offered on a Mac", got)
	}
	w.o.Probe = func(context.Context) hardware.Profile {
		mem := hardware.Memory{Total: 32 * gib, Free: 30 * gib}
		return hardware.Profile{OS: hardware.OS{System: "linux"}, Arch: "amd64", RAM: mem, GPU: "g",
			GPUs: []hardware.GPU{{ID: "g", Vendor: hardware.NVIDIA, Name: "NVIDIA GeForce RTX 5090", Driver: "620.1", Kind: hardware.Discrete, Memory: mem, Engine: []string{"CUDA0"}}}}
	}
	w.last = nil
	verdict := error(nil)
	w.o.Basalt = func(context.Context, *catalogue.Engine, string) (string, error) { return "/basalt", verdict }
	if got := view(); len(got) != 2 {
		t.Fatal("not offered", got)
	}
	w.install("fast")
	if l := w.opens(llm.Chat); !l.Basalt || l.Binary != "/basalt" || l.Vision != l.File || l != w.opens(llm.Look) {
		t.Fatalf("%+v", l)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "eyes"), []byte("eyes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "usual"), []byte("usual"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.o.Downloads.ImportFolder(t.Context(), w.dir); err != nil {
		t.Fatal(err)
	}
	if l := w.opens(llm.Look); l.Basalt {
		t.Error("the usual engine sees more of a picture")
	}
	l := w.opens(llm.Chat)
	if !l.Basalt {
		t.Error("the faster one goes first")
	}
	heard := make(chan string, 4)
	w.o.OnBroken = func(id string) { heard <- id }
	w.Engine(engines.State{Model: "fast", Phase: engines.Failed, Wanted: l.Window, Window: l.Window, Vision: true})
	if l := w.opens(llm.Chat); l.Basalt || l.Model != "usual" || w.Ordinary(t.Context(), "fast") != "usual" || <-heard != "fast" {
		t.Errorf("no way back: %+v", l)
	}
	w.broken = map[string]bool{}
	verdict = errors.New("unfit")
	if l := w.opens(llm.Chat); l.Basalt {
		t.Errorf("no way back when it is not even fit to start: %+v", l)
	}
	if w.opens(llm.Chat); <-heard != "fast" || len(heard) > 0 {
		t.Error("told more than once")
	}
}

func TestWhatIsWrongWithADriver(t *testing.T) {
	for version, want := range map[string]string{"": "missing", "535.10": "old", "620.1": ""} {
		p := hardware.WithEngineDevices(hardware.Profile{GPUs: []hardware.GPU{{ID: "a", Vendor: hardware.NVIDIA, Kind: hardware.Discrete, Driver: version}}}, nil)
		if got := summary(p); got.Driver != want {
			t.Errorf("%q: %+v", version, got)
		}
	}
}

func TestBasaltGoesFirstOnARM(t *testing.T) {
	usual, fast, light := entry("usual", "chat", 3, 6), entry("fast", "chat", 2, 6), entry("light", "chat", 1, 2)
	usual.Roles, fast.Roles, light.Roles = []string{"chat", "translate"}, []string{"chat", "translate"}, []string{"chat", "translate"}
	usual.Starter, fast.Starter = true, true
	fast.Engine = "pack"
	w := mac(t, usual, fast, light)
	w.list.Engines = []catalogue.Engine{{ID: "pack", Kind: "basalt", Requires: catalogue.Requires{OS: "windows", Arch: "arm64", MinDriver: "617.67"}}}
	w.o.Basalt = func(context.Context, *catalogue.Engine, string) (string, error) { return "/basalt", nil }
	card := "NVIDIA RTX Spark N1X (6144-core Blackwell RTX GPU)"
	w.o.Probe = func(context.Context) hardware.Profile {
		mem := hardware.Memory{Total: 100 * gib, Free: 90 * gib}
		return hardware.Profile{OS: hardware.OS{System: "windows"}, Arch: "arm64", RAM: mem, GPU: "g",
			GPUs: []hardware.GPU{{ID: "g", Vendor: hardware.NVIDIA, Name: card, Driver: "617.67", Kind: hardware.Unified, Memory: mem, Limit: 100 * gib, Engine: []string{"CUDA0"}}}}
	}
	best := func() (out string) {
		w.last = nil
		v, err := w.View(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, md := range v.Models {
			if len(md.BestFor) == 2 {
				out = md.ID
			}
		}
		return out
	}
	if got := best(); got != "fast" {
		t.Errorf("suggested %q", got)
	}
	w.install("usual")
	w.install("fast")
	w.last = nil
	if got := w.Chosen(t.Context(), llm.Chat); got != "fast" {
		t.Errorf("used %q", got)
	}
	w.broken = map[string]bool{"fast": true}
	if got := best(); got != "usual" || w.Chosen(t.Context(), llm.Chat) != "usual" {
		t.Errorf("no way back from an engine that does not run: %q", got)
	}
	w.broken = map[string]bool{}
	card = "NVIDIA RTX 4000 Ada"
	if got := best(); got != "usual" {
		t.Errorf("suggested %q for an older card", got)
	}
}
