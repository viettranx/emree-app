package api

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"localai/internal/ffmpeg"
	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/media"
	"localai/internal/models"
	"localai/internal/speech"
	"localai/internal/workflows/transcribe"
)

// first is the source for work that the person waits for: workflows, recordings, documents and pictures make room for it.
func (c *Core) first() llm.Source {
	return c.behind.First(c.sounds.First(c.desk.First(c.shop.First(c.Models))))
}

func (c *Core) openTranscripts(ctx context.Context) (err error) {
	c.sounds, err = transcribe.NewDesk(ctx, transcribe.DeskOptions{
		Store: c.store,
		Open: func(ctx context.Context) (transcribe.Model, string, error) {
			if !speech.Installed(c.SpeechEngine) {
				return nil, "", llm.ErrNoEngine
			}
			l, err := c.models.Listener(ctx)
			if err != nil {
				return nil, "", err
			}
			if !(c.together(ctx, llm.Chat, l.Need) && c.together(ctx, llm.Translate, l.Need)) {
				c.makeRoom()
			}
			e, err := c.openSpeech(ctx, l)
			if err != nil {
				return nil, "", err
			}
			return e, l.Model, nil
		},
		Turn: c.heavy.Take,
		GiveWay: func(ctx context.Context, role llm.Role) bool {
			if !c.settings.Bool("scheduler.chat_interrupts_runs") {
				return false
			}
			l, err := c.models.Listener(ctx)
			return err == nil && !c.together(ctx, role, l.Need)
		},
		Hold: func() time.Duration {
			return time.Duration(c.settings.Int("scheduler.chat_hold_seconds")) * time.Second
		},
		Rest: func(ctx context.Context, took time.Duration) error {
			c.breath.Worked(took)
			return c.breath.Wait(ctx)
		},
		FFmpeg: c.ffmpeg.Path,
		Emit:   c.emit,
	})
	return err
}

// openSpeech loads a speech model.
func (c *Core) openSpeech(ctx context.Context, l models.Listener) (*speech.Engine, error) {
	if !speech.Installed(c.SpeechEngine) {
		return nil, llm.ErrNoEngine
	}
	program, err := speech.For(c.SpeechEngine)
	if err != nil {
		return nil, err
	}
	began := time.Now()
	e, err := speech.Open(ctx, program, speech.Launch{Library: c.SpeechEngine, Model: l.File, CPU: l.CPU})
	if err != nil {
		return nil, err
	}
	c.log.Info("speech.opened", logging.ID("model", l.Model), logging.Took("open", time.Since(began)))
	return e, nil
}

// makeRoom unloads every model that nobody uses.
func (c *Core) makeRoom() {
	if c.engines != nil {
		c.engines.Rest()
		c.ear.Rest()
	}
}

// together says whether the model for a role may stay loaded beside something that needs so many bytes. One at a time is the rule: two that work at once are too much for most computers, also when the memory would do.
func (c *Core) together(ctx context.Context, role llm.Role, need int64) bool {
	return c.settings.Bool("scheduler.models_together") && c.models.Beside(ctx, role, need)
}

// TranscriptService writes recordings down. They run one after the other in the background.
// Events: transcript.progress while one is in work, transcript.changed when the list or a state is another one.
type TranscriptService struct {
	core *Core

	mu     sync.Mutex
	wanted string // the last chosen file, when only FFmpeg was missing
}

func NewTranscriptService(c *Core) *TranscriptService { return &TranscriptService{core: c} }

// Pick opens the system's dialog and takes the sound out of the chosen file. Data is nil when the person cancelled.
func (s *TranscriptService) Pick(ctx context.Context) Result[*transcribe.Item] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn file ghi âm hoặc video"), lang.T("Ghi âm và video"), "*.mp3;*.m4a;*.wav;*.aac;*.ogg;*.flac;*.aiff;*.mp4;*.mov;*.m4v;*.mkv;*.webm")
	}
	return s.take(ctx, path, err)
}

// PickAgain takes the last chosen file once more, after FFmpeg was fetched for it.
func (s *TranscriptService) PickAgain(ctx context.Context) Result[*transcribe.Item] {
	s.mu.Lock()
	path := s.wanted
	s.mu.Unlock()
	return s.take(ctx, path, nil)
}

func (s *TranscriptService) take(ctx context.Context, path string, err error) Result[*transcribe.Item] {
	return with(s.core, "Pick", func() (*transcribe.Item, error) {
		if err != nil || path == "" {
			return nil, err
		}
		f, err := files.OpenPicked(path) // only to see that it is a file that can be read
		if err != nil {
			return nil, err
		}
		_ = f.Close()
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		it, err := s.core.sounds.Add(ctx, filepath.Base(path), path)
		s.mu.Lock()
		s.wanted = ""
		if errors.Is(err, media.ErrNoDecoder) {
			s.wanted = path
		}
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return &it, nil
	})
}

// Start begins with a chosen recording. An empty language lets the model find out.
func (s *TranscriptService) Start(ctx context.Context, id string, language string, words []string) Result[bool] {
	return s.do("Start", func() error { return s.core.sounds.Start(ctx, id, language, words) })
}

func (s *TranscriptService) List(ctx context.Context) Result[[]transcribe.Item] {
	return with(s.core, "List", func() ([]transcribe.Item, error) { return s.core.sounds.List(ctx) })
}

func (s *TranscriptService) Get(ctx context.Context, id string) Result[transcribe.Transcript] {
	return with(s.core, "Get", func() (transcribe.Transcript, error) { return s.core.sounds.Get(ctx, id) })
}

func (s *TranscriptService) Pause(ctx context.Context, id string) Result[bool] {
	return s.do("Pause", func() error { return s.core.sounds.Pause(ctx, id) })
}

func (s *TranscriptService) Resume(ctx context.Context, id string) Result[bool] {
	return s.do("Resume", func() error { return s.core.sounds.Resume(ctx, id) })
}

// Delete removes a recording and its text from the app. The person's own file stays.
func (s *TranscriptService) Delete(ctx context.Context, id string) Result[bool] {
	return s.do("Delete", func() error { return s.core.sounds.Remove(ctx, id) })
}

// Edit changes the words of one line.
func (s *TranscriptService) Edit(ctx context.Context, id string, seq int, text string) Result[bool] {
	return s.do("Edit", func() error { return s.core.sounds.Edit(ctx, id, seq, text) })
}

// Save asks for a folder and writes the text there: "text", "times" for a text with the time of each line, or "srt". Data is the name of the file, or empty when the person cancelled.
func (s *TranscriptService) Save(ctx context.Context, id string, kind string) Result[string] {
	dir, err := s.core.pick(lang.T("Lưu bản chép lời vào thư mục"))
	return with(s.core, "Save", func() (string, error) {
		if err != nil || dir == "" {
			return "", err
		}
		t, err := s.core.sounds.Get(ctx, id)
		if err != nil {
			return "", err
		}
		text, ext := transcribe.Text(t.Said(), kind == "times"), ".txt"
		if kind == "srt" {
			text, ext = transcribe.SRT(t.Said()), ".srt"
		}
		return files.SavePicked(dir, strings.TrimSuffix(t.Name, filepath.Ext(t.Name))+ext, strings.NewReader(text))
	})
}

func (s *TranscriptService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}

// FFmpegService fetches the program for recordings that the system cannot read.
// Event: ffmpeg.state while it is fetched, and once more at the end.
type FFmpegService struct{ core *Core }

func NewFFmpegService(c *Core) *FFmpegService { return &FFmpegService{c} }

func (s *FFmpegService) Status() Result[ffmpeg.Status] {
	return with(s.core, "Status", func() (ffmpeg.Status, error) { return s.core.ffmpeg.Status(), nil })
}

// Fetch answers when the program is in its place.
func (s *FFmpegService) Fetch(ctx context.Context) Result[bool] {
	return with(s.core, "Fetch", func() (bool, error) {
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		tell := func(now ffmpeg.Status) { s.core.emit("ffmpeg.state", now) }
		err := s.core.ffmpeg.Fetch(ctx, tell)
		if !errors.Is(err, ffmpeg.ErrBusy) {
			tell(s.core.ffmpeg.Status())
		}
		return err == nil, err
	})
}

func (s *FFmpegService) Stop() Result[bool] {
	return with(s.core, "Stop", func() (bool, error) { s.core.ffmpeg.Stop(); return true, nil })
}
