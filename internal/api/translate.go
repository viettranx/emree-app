package api

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"time"

	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/ocr"
	"localai/internal/parsers"
	"localai/internal/storage"
	"localai/internal/workflows/translate"
)

// newWorker reads untrusted files in a process of its own.
func (c *Core) newWorker() (*parsers.Worker, error) {
	w, err := parsers.NewWorker(storage.CacheDir(c.store.Dir))
	if err == nil && !parsers.ReadsScans() {
		w.See = ocr.With(c.first)
	}
	return w, err
}

// openTranslations starts the desk. It goes after the models and before the chat, whose questions it makes room for.
func (c *Core) openTranslations(ctx context.Context) error {
	worker, err := c.newWorker()
	if err != nil {
		return err
	}
	t, err := translate.New(ctx, c.store, c.files, c.Models, worker, "[Chưa dịch được]")
	if err != nil {
		return err
	}
	c.desk = translate.NewDesk(t, translate.DeskOptions{
		GiveWay: func(ctx context.Context, role llm.Role) bool {
			// For pictures and sound the shared model may have to be opened again with another part.
			more := role == llm.Look || role == llm.Hear || role == llm.Read
			return c.settings.Bool("scheduler.chat_interrupts_runs") && (more || !c.models.Shared(ctx))
		},
		Hold: func() time.Duration {
			return time.Duration(c.settings.Int("scheduler.chat_hold_seconds")) * time.Second
		},
		First: func(s llm.Source) llm.Source { return c.behind.First(c.sounds.First(c.shop.First(s))) },
		Turn:  c.heavy.Take,
		Emit:  c.emit,
	})
	return nil
}

// TranslateService translates pasted texts and documents. Documents run one after the other in the background.
// Events: translate.text and translate.text_done for texts; translate.progress and translate.changed for documents.
type TranslateService struct{ core *Core }

func NewTranslateService(c *Core) *TranslateService { return &TranslateService{c} }

// Languages holds the languages of a translation. An empty Source means that the app finds out itself.
type Languages struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// StartText translates a pasted text and returns its id.
func (s *TranslateService) StartText(text string, l Languages) Result[string] {
	return with(s.core, "StartText", func() (string, error) {
		return s.core.desk.StartText(text, translate.Options{Source: l.Source, Target: l.Target})
	})
}

func (s *TranslateService) StopText(id string) Result[bool] {
	return with(s.core, "StopText", func() (bool, error) { s.core.desk.StopText(id); return true, nil })
}

// GetText returns the checked translation after translate.text_done. Pieces shown before are not checked yet.
func (s *TranslateService) GetText(id string) Result[translate.TextResult] {
	return with(s.core, "GetText", func() (translate.TextResult, error) { return s.core.desk.TextOf(id) })
}

// PickedFile stands for a file the person chose. The page gets no path, so it can only name files that were really chosen.
type PickedFile struct {
	Token string `json:"token"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
}

// PickDocument opens the system's dialog. Data is nil when the person cancelled.
func (s *TranslateService) PickDocument() Result[*PickedFile] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn tài liệu cần dịch"), lang.T("Tài liệu"), "*.docx;*.txt;*.md")
	}
	return with(s.core, "PickDocument", func() (*PickedFile, error) {
		if err != nil || path == "" {
			return nil, err
		}
		if _, err := parsers.FormatOf(path); err != nil {
			return nil, err
		}
		f, err := files.OpenPicked(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return nil, err
		}
		p := &PickedFile{rand.Text(), filepath.Base(path), st.Size()}
		s.core.mu.Lock()
		defer s.core.mu.Unlock()
		s.core.picked = map[string]string{p.Token: path} // choosing another file drops the one before
		return p, nil
	})
}

// StartDocument copies the chosen file into the app and puts it in the queue. The original is never changed.
func (s *TranslateService) StartDocument(ctx context.Context, token string, l Languages) Result[string] {
	return with(s.core, "StartDocument", func() (string, error) {
		s.core.mu.Lock()
		path := s.core.picked[token]
		s.core.mu.Unlock()
		if path == "" {
			return "", errNoFile
		}
		f, err := files.OpenPicked(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		run, err := s.core.desk.Create(ctx, filepath.Base(path), f, translate.Options{Source: l.Source, Target: l.Target})
		if err != nil {
			return "", err
		}
		s.core.mu.Lock()
		delete(s.core.picked, token)
		s.core.mu.Unlock()
		return run, s.core.desk.Start(ctx, run)
	})
}

func (s *TranslateService) ListDocuments(ctx context.Context) Result[[]translate.Item] {
	return with(s.core, "ListDocuments", func() ([]translate.Item, error) { return s.core.desk.List(ctx) })
}

// GetDocument returns what came out of a finished document.
func (s *TranslateService) GetDocument(ctx context.Context, run string) Result[translate.Result] {
	return with(s.core, "GetDocument", func() (translate.Result, error) { return s.core.desk.Result(ctx, run) })
}

// Pause finishes the paragraph in work first.
func (s *TranslateService) Pause(ctx context.Context, run string) Result[bool] {
	return s.do("Pause", func() error { return s.core.desk.Pause(ctx, run) })
}

// Resume goes on with a paused, interrupted or failed document. What is translated already stays.
func (s *TranslateService) Resume(ctx context.Context, run string) Result[bool] {
	return s.do("Resume", func() error { return s.core.desk.Start(ctx, run) })
}

func (s *TranslateService) Cancel(ctx context.Context, run string) Result[bool] {
	return s.do("Cancel", func() error { return s.core.desk.Cancel(ctx, run) })
}

// Delete removes a document and its results from the app. The original and saved copies stay.
func (s *TranslateService) Delete(ctx context.Context, run string) Result[bool] {
	return s.do("Delete", func() error { return s.core.desk.Remove(ctx, run) })
}

// OpenResult shows a finished file in the person's own program.
func (s *TranslateService) OpenResult(ctx context.Context, artifact string) Result[bool] {
	return s.do("OpenResult", func() error {
		rel, err := s.core.desk.ArtifactPath(ctx, artifact)
		if err != nil {
			return err
		}
		return s.core.System.OpenFile(filepath.Join(s.core.store.Dir, filepath.FromSlash(rel)))
	})
}

// SaveResult asks for a folder and puts a copy there. Data is the name the copy got, or empty when the person cancelled.
func (s *TranslateService) SaveResult(ctx context.Context, artifact string) Result[string] {
	dir, err := s.core.pick(lang.T("Lưu bản dịch vào thư mục"))
	return with(s.core, "SaveResult", func() (string, error) {
		if err != nil || dir == "" {
			return "", err
		}
		rel, err := s.core.desk.ArtifactPath(ctx, artifact)
		if err != nil {
			return "", err
		}
		root, err := s.core.store.Root()
		if err != nil {
			return "", err
		}
		defer root.Close()
		f, err := root.Open(rel)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return files.SavePicked(dir, filepath.Base(rel), f)
	})
}

func (s *TranslateService) ListTerms(ctx context.Context) Result[[]translate.Term] {
	return with(s.core, "ListTerms", func() ([]translate.Term, error) { return s.core.desk.Terms(ctx) })
}

func (s *TranslateService) SaveTerm(ctx context.Context, t translate.Term) Result[translate.Term] {
	return with(s.core, "SaveTerm", func() (translate.Term, error) { return s.core.desk.SaveTerm(ctx, t) })
}

func (s *TranslateService) DeleteTerm(ctx context.Context, id int64) Result[bool] {
	return s.do("DeleteTerm", func() error { return s.core.desk.DeleteTerm(ctx, id) })
}

func (s *TranslateService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}
