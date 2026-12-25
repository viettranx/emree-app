// Command localai is the desktop app.
package main

import (
	"context"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"localai/frontend"
	"localai/internal/api"
	"localai/internal/brand"
	"localai/internal/engines"
	"localai/internal/hardware"
	"localai/internal/lang"
	"localai/internal/media"
	"localai/internal/parsers"
	"localai/internal/pdf"
	"localai/internal/platform"
	"localai/internal/speech"
	"localai/internal/storage"
)

func main() {
	// This program also starts as the guard of an engine, which ends the engine when the app is gone. That start must not open a window.
	engines.Supervise()
	// And it starts to hold a speech model, whose engine is a library that must not be able to end the app.
	// And once for each document, to read an untrusted file apart from the app.
	// The same for each recording, where the decoder of the system is a library.
	// And for each PDF it makes, because WebKit has to run on the first thread of a process.
	// And to remove the files of the window once the window is gone, after the person deleted all data.
	// It also starts apart from the app to ask the graphics drivers about this machine: they may crash.
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		run := map[string]func(io.Reader, io.Writer) error{"parse": parsers.RunWorker, "hardware": hardware.RunChild, "speech": speech.RunChild, "sound": media.RunChild, "pdf": pdf.RunChild, "forget": forget}[os.Args[2]]
		if run == nil || run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	// LOCALAI_DATA_DIR lets a developer use a throwaway folder instead of the usual place.
	core := api.New(os.Getenv("LOCALAI_DATA_DIR"))
	windowData := ""
	if runtime.GOOS == "windows" {
		windowData = core.WindowDir()
	}
	shell := platform.New(platform.Options{
		WindowData:   windowData,
		Name:         brand.Current.Name,
		ID:           brand.Current.ID,
		Icon:         brand.Icon,
		NVIDIADriver: storage.NVIDIADriver(),
		Assets:       frontend.Assets(),
		Menu:         menuText(),
		Services: []platform.Service{
			platform.Bind(api.NewSystemService(core)),
			platform.Bind(api.NewSettingsService(core)),
			platform.Bind(api.NewUpdateService(core)),
			platform.Bind(api.NewFilesService(core)),
			platform.Bind(api.NewPrivacyService(core)),
			platform.Bind(api.NewChatService(core)),
			platform.Bind(api.NewWebService(core)),
			platform.Bind(api.NewModelsService(core)),
			platform.Bind(api.NewDriverService(core)),
			platform.Bind(api.NewVCService(core)),
			platform.Bind(api.NewTranslateService(core)),
			platform.Bind(api.NewVoiceService(core)),
			platform.Bind(api.NewTranscriptService(core)),
			platform.Bind(api.NewFFmpegService(core)),
			platform.Bind(api.NewWorkflowService(core)),
			platform.Bind(api.NewBotsService(core)),
			platform.Bind(api.NewKnowledgeService(core)),
			platform.Bind(api.NewReportsService(core)),
			platform.Bind(api.NewFashionService(core)),
			platform.Bind(api.NewPicturesService(core)),
			platform.Bind(api.NewSpeakService(core)),
		},
		OnWake: core.Recheck,
		OnShutdown: func() {
			core.Close()
			if windowData != "" && core.Deleted() {
				forgetLater(windowData)
			}
		},
		OnDrop: core.Dropped,
	})
	core.System = shell
	core.OnLanguage = func() { shell.Relabel(menuText()) }
	core.Engine = enginePath()
	core.SpeechEngine = filepath.Join(filepath.Dir(filepath.Dir(core.Engine)), "speech")
	if p := os.Getenv("LOCALAI_SPEECH_ENGINE"); p != "" {
		core.SpeechEngine = p
	}
	// Only now: a second copy of the app has ended inside platform.New, so it can never touch the data.
	core.Open(context.Background())
	if err := shell.Run(); err != nil {
		log.Fatal(err)
	}
}

func menuText() platform.MenuText {
	return platform.MenuText{Open: lang.T("Mở %s", brand.Current.Name), Quit: lang.T("Thoát")}
}

// forget removes the files of the window. It outlives the app for a moment.
func forget(in io.Reader, _ io.Writer) error {
	dir, err := io.ReadAll(io.LimitReader(in, 1<<16))
	if err != nil {
		return err
	}
	return storage.EraseWindow(string(dir), time.Minute)
}

// forgetLater starts forget in a process of its own, because Windows keeps these files locked until the app has ended.
func forgetLater(dir string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	c := exec.Command(self, "worker", "forget")
	in, err := c.StdinPipe()
	if err != nil || c.Start() != nil {
		return
	}
	_, _ = io.WriteString(in, dir)
	_ = in.Close()
}

// enginePath is where the installer puts the engine, next to the app itself. LOCALAI_ENGINE lets a developer use another one.
func enginePath() string {
	if p := os.Getenv("LOCALAI_ENGINE"); p != "" {
		return p
	}
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(self), "engine", name)
}
