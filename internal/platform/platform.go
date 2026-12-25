// Package platform is the only place that touches Wails. The rest of the app sees plain Go types.
package platform

import (
	"io/fs"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// quitLimit is how long a normal quit may take. Wails has been seen to freeze while quitting on Windows; by then our own clean-up is done.
const quitLimit = 8 * time.Second

// Sizes of the window, in points: a screen of 4K at 150 % has 2560 x 1440 of them.
const (
	leastWidth, leastHeight = 960, 640
	usualWidth, usualHeight = 1280, 800
	mostWidth, mostHeight   = 1920, 1200 // wider than this, a page only gets more empty space
)

// windowSize is three quarters of the width of a screen and most of its height, but not more than fits.
func windowSize(width, height int) (int, int) {
	side := func(part, all, least, usual, most int) int {
		return max(min(max(part, usual), most, all*19/20), least)
	}
	return side(width*3/4, width, leastWidth, usualWidth, mostWidth), side(height*17/20, height, leastHeight, usualHeight, mostHeight)
}

// Options describes the window and what happens around it. Callbacks may run on any goroutine.
type Options struct {
	Name, ID string
	// NVIDIADriver is the version of the driver on Linux. It decides how the window is drawn, see drawOnCard.
	NVIDIADriver string
	Icon         []byte // PNG
	// WindowData is the folder for the files of the window on Windows. The other systems choose it themselves.
	WindowData string
	Assets     fs.FS
	Services   []Service
	Menu       MenuText
	// OnWake runs after the computer wakes up. OnShutdown runs once, before the program ends.
	OnWake, OnShutdown func()
	// OnDrop gets the paths of files that the person let go over a part of the page with the attribute data-file-drop-target, and its value.
	OnDrop func(part string, paths []string)
}

// MenuText holds the words of the tray menu.
type MenuText struct{ Open, Quit string }

// Service is something the page may call.
type Service = application.Service

// Bind lets the page call the methods of v.
func Bind[T any](v *T) Service { return application.NewService(v) }

// Shell is the window, the tray icon and the system functions.
type Shell struct {
	app      *application.App
	win      *application.WebviewWindow
	quitting atomic.Bool
	leaving  chan struct{} // closed when the app has begun to end

	open, quit *application.MenuItem
}

// New builds the shell. Closing the window hides it; only Quit ends the app.
func New(o Options) *Shell {
	drawOnCard(o.NVIDIADriver)
	s := &Shell{leaving: make(chan struct{})}
	leave := sync.OnceFunc(func() { close(s.leaving) })
	s.app = application.New(application.Options{
		Name:           o.Name,
		Assets:         application.AssetOptions{Handler: application.BundledAssetFileServer(o.Assets)},
		Services:       o.Services,
		OnShutdown:     func() { leave(); o.OnShutdown() },
		SingleInstance: &application.SingleInstanceOptions{UniqueID: o.ID, OnSecondInstanceLaunch: func(application.SecondInstanceData) { s.Show() }},
		Windows:        application.WindowsOptions{WebviewUserDataPath: o.WindowData},
		// The desktop finds the name and icon of the window through the .desktop file that is called like this id.
		Linux: application.LinuxOptions{ApplicationID: o.ID},
	})
	s.win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: o.Name, Width: usualWidth, Height: usualHeight, MinWidth: leastWidth, MinHeight: leastHeight,
		Hidden:         true, // until it has its size, see fit
		EnableFileDrop: true,
		// The page opens the microphone only after a click on its button, and macOS still asks the person itself.
		Permissions: map[application.PermissionType]application.Permission{application.PermissionMicrophone: application.PermissionAllow},
		Mac:         application.MacWindow{TitleBar: application.MacTitleBarHiddenInset, InvisibleTitleBarHeight: 40},
	})
	s.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !s.quitting.Load() {
			s.win.Hide()
			e.Cancel()
		}
	})
	// The list of dropped files comes back through the page, which could name others. macOS tells of the drop itself, so there a list without one
	// is not taken. Windows and Linux have no such event.
	performed := make(chan time.Time, 1)
	s.win.OnWindowEvent(events.Mac.WindowFileDraggingPerformed, func(*application.WindowEvent) {
		select {
		case <-performed:
		default:
		}
		performed <- time.Now()
	})
	s.win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if runtime.GOOS == "darwin" && !justNow(performed) {
			return
		}
		if to := e.Context().DropTargetDetails(); to != nil {
			o.OnDrop(to.Attributes["data-file-drop-target"], e.Context().DroppedFiles())
		}
	})
	s.app.Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) { o.OnWake() })
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { s.fit() })
	// Clicking the Dock icon brings a hidden window back.
	s.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { s.Show() })

	tray := s.app.SystemTray.New()
	if runtime.GOOS != "darwin" {
		tray.SetIcon(o.Icon) // only macOS recolours a template, and a black one cannot be seen on a dark bar
	} else {
		tray.SetTemplateIcon(icons.SystrayMacTemplate)
	}
	menu := s.app.NewMenu()
	s.open = menu.Add(o.Menu.Open).OnClick(func(*application.Context) { s.Show() })
	menu.AddSeparator()
	s.quit = menu.Add(o.Menu.Quit).OnClick(func(*application.Context) { s.Quit() })
	tray.SetMenu(menu)
	return s
}

// justNow says whether the system told of a drop in the last seconds. Its event and the list travel on different ways, so it may come a little later.
func justNow(performed <-chan time.Time) bool {
	select {
	case at := <-performed:
		return time.Since(at) < 5*time.Second
	case <-time.After(time.Second):
		return false
	}
}

// fit gives the window a size that suits the screen and shows it. The system names its screens only once the app runs, and a window that is
// still being made forgets the size, so this looks until it has it. After half a second the window comes in any case.
func (s *Shell) fit() {
	defer s.win.Show()
	for range 25 {
		if screen := s.app.Screen.GetPrimary(); screen != nil && screen.WorkArea.Width > 0 {
			width, height := windowSize(screen.WorkArea.Width, screen.WorkArea.Height)
			if w, h := s.win.Size(); w == width && h == height {
				s.win.Center()
				return
			}
			s.win.SetSize(width, height)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Run shows the window and returns when the app ends.
func (s *Shell) Run() error { return s.app.Run() }

// Show brings the window to the front.
func (s *Shell) Show() { s.win.Show(); s.win.Focus() }

// Quit ends the app.
func (s *Shell) Quit() {
	s.quitting.Store(true)
	time.AfterFunc(quitLimit, func() { os.Exit(0) })
	s.app.Quit()
}

// Relabel gives the tray menu other words, in another language.
func (s *Shell) Relabel(m MenuText) {
	s.open.SetLabel(m.Open)
	s.quit.SetLabel(m.Quit)
}

// Emit sends an event to the page.
func (s *Shell) Emit(name string, data any) { s.app.Event.Emit(name, data) }

// cancelled is the text of the error that Wails gives on Windows when a dialog is closed without a choice. The error itself is internal to it.
// The other systems give an empty choice.
const cancelled = "cancelled by user"

// unlessCancelled turns a dialog that was closed without a choice into an empty choice on every system.
func unlessCancelled[T any](chosen T, err error) (T, error) {
	if err != nil && err.Error() == cancelled {
		var none T
		return none, nil
	}
	return chosen, err
}

// PickFolder opens the system's folder dialog. An empty path means the person cancelled.
func (s *Shell) PickFolder(title string) (string, error) {
	return unlessCancelled(s.app.Dialog.OpenFile().SetTitle(title).CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).AttachToWindow(s.win).PromptForSingleSelection())
}

// PickFile opens the system's file dialog for files with these endings, for example "*.docx;*.txt". An empty path means the person cancelled.
func (s *Shell) PickFile(title, kind, endings string) (string, error) {
	return unlessCancelled(s.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).AddFilter(kind, endings).AttachToWindow(s.win).PromptForSingleSelection())
}

// PickFiles is PickFile for several files at once. No path means the person cancelled.
func (s *Shell) PickFiles(title, kind, endings string) ([]string, error) {
	return unlessCancelled(s.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).AddFilter(kind, endings).AttachToWindow(s.win).PromptForMultipleSelection())
}

// OpenFile shows a file in the program the system uses for it. Only files the app made itself may be given.
func (s *Shell) OpenFile(path string) error { return s.app.Browser.OpenFile(path) }

// OpenPage shows a web page in the browser of the system. Only the address of a page that an answer names as its source may be given.
func (s *Shell) OpenPage(address string) error { return s.app.Browser.OpenURL(address) }

// SetStartAtLogin adds or removes the login entry of the system.
func (s *Shell) SetStartAtLogin(on bool) error {
	if on {
		return s.app.Autostart.Enable()
	}
	return s.app.Autostart.Disable()
}

// StartsAtLogin reports whether the login entry exists.
func (s *Shell) StartsAtLogin() (bool, error) { return s.app.Autostart.IsEnabled() }
