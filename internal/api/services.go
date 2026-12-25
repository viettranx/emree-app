package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"localai/internal/brand"
	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/settings"
)

// SystemService answers questions about the app itself.
type SystemService struct{ core *Core }

// NewSystemService returns the service over c. The other constructors do the same.
func NewSystemService(c *Core) *SystemService { return &SystemService{c} }

// AppInfo is shown in the sidebar and on the about page. Problem is set when the data could not be opened.
type AppInfo struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	OS      string   `json:"os"`
	Problem *Failure `json:"problem"`
}

func (s *SystemService) GetAppInfo() Result[AppInfo] {
	i := AppInfo{Name: brand.Current.Name, Version: brand.Version, OS: runtime.GOOS}
	if p := s.core.problem(); p != nil {
		i.Problem = failure(p)
	}
	return answer(s.core.log, "GetAppInfo", i, nil)
}

func (s *SystemService) GetStartAtLogin() Result[bool] {
	on, err := s.core.System.StartsAtLogin()
	return answer(s.core.log, "GetStartAtLogin", on, err)
}

// SetStartAtLogin returns what the system really did. It waits its turn like data calls do, so it cannot bring the entry back during a deletion.
func (s *SystemService) SetStartAtLogin(on bool) Result[bool] {
	return with(s.core, "SetStartAtLogin", func() (bool, error) {
		if err := s.core.System.SetStartAtLogin(on); err != nil {
			return false, err
		}
		return s.core.System.StartsAtLogin()
	})
}

// Quit ends the app shortly after answering. It also works when the data could not be opened or was deleted.
func (s *SystemService) Quit() Result[bool] {
	s.core.quitSoon()
	return answer(s.core.log, "Quit", true, nil)
}

// SettingsService reads and changes settings.
type SettingsService struct{ core *Core }

func NewSettingsService(c *Core) *SettingsService { return &SettingsService{c} }

func (s *SettingsService) GetAll() Result[map[string]any] {
	return with(s.core, "GetAll", func() (map[string]any, error) { return s.core.settings.All(), nil })
}

func (s *SettingsService) Set(ctx context.Context, key string, value any) Result[bool] {
	return with(s.core, "Set", func() (bool, error) {
		raw, err := json.Marshal(value)
		if err != nil {
			return false, settings.ErrInvalid
		}
		return true, s.core.settings.Set(ctx, key, raw)
	})
}

// UseLanguage is for a page that opens while the data cannot be read: it still knows the language of the last time, and the message about the data should be in it. With open data the setting decides, and this does nothing.
func (s *SettingsService) UseLanguage(code string) Result[bool] {
	if s.core.problem() == nil {
		return Result[bool]{OK: true}
	}
	lang.Set(code)
	if s.core.OnLanguage != nil {
		s.core.OnLanguage()
	}
	return Result[bool]{OK: true, Data: true}
}

func (s *SettingsService) ResetToDefault(ctx context.Context, key string) Result[bool] {
	return with(s.core, "ResetToDefault", func() (bool, error) { return true, s.core.settings.Reset(ctx, key) })
}

// FilesService manages the folders the person allowed.
type FilesService struct{ core *Core }

func NewFilesService(c *Core) *FilesService { return &FilesService{c} }

// Folder is a grant with a name and a place that are easy to read.
type Folder struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Place string      `json:"place"`
	Mode  files.Mode  `json:"mode"`
	State files.State `json:"state"`
}

// CheckGrants looks at every granted folder again and returns them.
func (s *FilesService) CheckGrants(ctx context.Context) Result[[]Folder] {
	return with(s.core, "CheckGrants", func() ([]Folder, error) {
		list, err := s.core.files.Check(ctx)
		out := make([]Folder, len(list))
		home, _ := os.UserHomeDir()
		for i, g := range list {
			out[i] = Folder{g.ID, filepath.Base(g.Path), place(g.Path, home), g.Mode, g.State}
		}
		return out, err
	})
}

// PickAndGrantFolder opens the system's dialog. Data is false when the person cancelled.
func (s *FilesService) PickAndGrantFolder(ctx context.Context, mode files.Mode) Result[bool] {
	path, err := s.core.pick(lang.T("Cho phép một thư mục"))
	return with(s.core, "PickAndGrantFolder", func() (bool, error) {
		if err != nil || path == "" {
			return false, err
		}
		if _, err := s.core.files.Allow(ctx, path, mode); err != nil {
			return false, err
		}
		return true, nil
	})
}

func (s *FilesService) SetGrantMode(ctx context.Context, id string, mode files.Mode) Result[bool] {
	return with(s.core, "SetGrantMode", func() (bool, error) { return true, s.core.files.SetMode(ctx, id, mode) })
}

func (s *FilesService) RevokeGrant(ctx context.Context, id string) Result[bool] {
	return with(s.core, "RevokeGrant", func() (bool, error) { return true, s.core.files.Revoke(ctx, id) })
}

var homeNames = map[string]string{"Documents": "Tài liệu", "Desktop": "Màn hình chính", "Downloads": "Tải về", "Pictures": "Hình ảnh", "Movies": "Phim", "Music": "Nhạc"}

// place writes a path the way people read it: "Tài liệu › Hợp đồng".
func place(path, home string) string {
	shown := path
	if rel, err := filepath.Rel(home, path); err == nil && home != "" && filepath.IsLocal(rel) && rel != "." {
		shown = rel
	} else if rest, ok := strings.CutPrefix(path, "/Volumes/"); ok {
		shown = rest
	}
	parts := strings.FieldsFunc(shown, func(r rune) bool { return r == filepath.Separator })
	if len(parts) > 0 && shown != path {
		if n, ok := homeNames[parts[0]]; ok {
			parts[0] = lang.T(n)
		}
	}
	return strings.Join(parts, " › ")
}
