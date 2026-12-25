package api

import (
	"context"
	"encoding/base64"
	"io"
	"path/filepath"
	"strings"

	"localai/internal/catalogue"
	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/media"
	"localai/internal/pykit"
	"localai/internal/speak"
	"localai/internal/workflows/transcribe"
)

// SpeakView is all that the page for reading aloud shows.
type SpeakView struct {
	Pack    *FashionPack   `json:"pack"` // nil: not on this system
	Voices  []speak.Voice  `json:"voices"`
	Reading *speak.Reading `json:"reading"`
	Listens bool           `json:"listens"` // a speech model is here, so every sentence is listened to again
	Most    int            `json:"most"`    // letters
}

// SpokenText is the text of a document that the person chose.
type SpokenText struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Cut  bool   `json:"cut"` // it had more than can be read
}

// SpeakService reads texts aloud. When something changed comes the event speak.changed.
type SpeakService struct{ core *Core }

func NewSpeakService(c *Core) *SpeakService { return &SpeakService{c} }

func (c *Core) voices() []*catalogue.Model {
	return pykit.Find(c.list(), speak.Kind, speak.Role, pykit.Here())
}

func (c *Core) openReader(ctx context.Context) (err error) {
	c.reader, err = speak.NewDesk(ctx, speak.Options{
		Store:  c.store,
		Emit:   c.emit,
		FFmpeg: func() string { return c.ffmpeg.Path() },
		Open: func(ctx context.Context) (speak.Engine, error) {
			for _, m := range c.voices() {
				if !c.voice.Ready(m) {
					continue
				}
				dirs, err := c.voice.Dirs(ctx, m)
				if err != nil {
					return nil, err
				}
				return speak.Open(ctx, c.voice.Python(m), dirs[0])
			}
			return nil, errNoPack
		},
		Listen: func(ctx context.Context, use func(context.Context, transcribe.Hearer) error) error {
			if _, err := c.models.Listener(ctx); err != nil {
				return err // without waiting for a turn first
			}
			leave, err := c.heavy.Take(ctx)
			if err != nil {
				return err
			}
			defer leave()
			err = c.sounds.Borrow(ctx, use)
			if err != nil && ctx.Err() == nil {
				c.log.Fail("speak.not_heard")
			}
			return err
		},
	})
	return err
}

func (s *SpeakService) View(ctx context.Context) Result[SpeakView] {
	return with(s.core, "SpeakView", func() (v SpeakView, err error) {
		v.Most = speak.MaxLetters
		if v.Voices, err = speak.Voices(); err != nil {
			return v, err
		}
		for _, m := range s.core.voices() {
			here, err := s.core.voice.Here(ctx, m)
			if err != nil {
				return v, err
			}
			pack, err := s.core.voiceKit.view(ctx, m, here)
			if err != nil {
				return v, err
			}
			v.Pack = &pack
			break
		}
		_, hears := s.core.models.Listener(ctx)
		v.Listens = hears == nil
		v.Reading, err = s.core.reader.Current(ctx)
		return v, err
	})
}

// Fetch starts the download of the voices.
func (s *SpeakService) Fetch(ctx context.Context) Result[bool] {
	return s.do("FetchVoices", func() error {
		for _, m := range s.core.voices() {
			return s.core.downloads.Start(ctx, m.ID)
		}
		return errNoPack
	})
}

// RemovePack deletes the voices. What was read stays.
func (s *SpeakService) RemovePack(ctx context.Context) Result[bool] {
	return s.do("RemoveVoices", func() error {
		for _, m := range s.core.voices() {
			return s.core.voiceKit.remove(ctx, m)
		}
		return errNoPack
	})
}

// PickText opens the system's dialog and returns the words of a document. Data is nil when the person cancelled.
func (s *SpeakService) PickText(ctx context.Context) Result[*SpokenText] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn tệp để đọc"), lang.T("Tài liệu"), "*.docx;*.pdf;*.html;*.htm;*.txt;*.md")
	}
	return with(s.core, "PickText", func() (*SpokenText, error) {
		if err != nil || path == "" {
			return nil, err
		}
		file, err := s.core.readPicked(ctx, path)
		if err != nil {
			return nil, err
		}
		t := &SpokenText{Name: strings.TrimSuffix(file.Name, filepath.Ext(file.Name)), Text: file.Text}
		if r := []rune(file.Text); len(r) > speak.MaxLetters {
			t.Text, t.Cut = string(r[:speak.MaxLetters]), true
		}
		return t, nil
	})
}

// Start reads a text in place of the one before.
func (s *SpeakService) Start(ctx context.Context, order speak.Order) Result[bool] {
	return s.do("StartReading", func() error { return s.core.reader.Start(ctx, order) })
}

// Stop ends the work. What was read can be heard and saved.
func (s *SpeakService) Stop(ctx context.Context) Result[bool] {
	return s.do("StopReading", func() error { s.core.reader.Stop(); return nil })
}

// Go goes on after a stop or a failure.
func (s *SpeakService) Go(ctx context.Context) Result[bool] {
	return s.do("GoOnReading", func() error { return s.core.reader.Go(ctx) })
}

// Clear deletes the reading.
func (s *SpeakService) Clear(ctx context.Context) Result[bool] {
	return s.do("ClearReading", func() error { return s.core.reader.Clear(ctx) })
}

// Voice reads everything again with another voice.
func (s *SpeakService) Voice(ctx context.Context, voice string) Result[bool] {
	return s.do("ReadingVoice", func() error { return s.core.reader.Voice(ctx, voice) })
}

// Redo reads one sentence again. say is what to say in its place, or empty.
func (s *SpeakService) Redo(ctx context.Context, seq int, say string) Result[bool] {
	return s.do("RedoSentence", func() error { return s.core.reader.Redo(ctx, seq, say) })
}

// Pace changes the speed and the pause between paragraphs.
func (s *SpeakService) Pace(ctx context.Context, speed float64, gap int) Result[bool] {
	return s.do("ReadingPace", func() error { return s.core.reader.Pace(ctx, speed, gap) })
}

// Sound returns a sentence as an address that the page can play.
func (s *SpeakService) Sound(ctx context.Context, seq int) Result[string] {
	return s.address("SentenceSound", func() ([]byte, error) { return s.core.reader.Sound(ctx, seq) })
}

// Sample lets a voice say a few words.
func (s *SpeakService) Sample(ctx context.Context, voice string) Result[string] {
	return s.address("VoiceSample", func() ([]byte, error) { return s.core.reader.Sample(ctx, voice) })
}

func (s *SpeakService) address(call string, read func() ([]byte, error)) Result[string] {
	return with(s.core, call, func() (string, error) {
		b, err := read()
		if err != nil {
			return "", err
		}
		return "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}

// Save asks for a folder and writes the reading there as "m4a" or "wav". Data is the name the file got, or empty when the person cancelled.
func (s *SpeakService) Save(ctx context.Context, kind string) Result[string] {
	if kind == "m4a" && s.core.problem() == nil && s.core.ffmpeg.Path() == "" {
		return with(s.core, "SaveReading", func() (string, error) { return "", media.ErrNoDecoder }) // before the dialog
	}
	dir, err := s.core.pick(lang.T("Chọn nơi lưu"))
	return with(s.core, "SaveReading", func() (name string, _ error) {
		if err != nil || dir == "" {
			return "", err
		}
		err := s.core.reader.Export(ctx, kind, func(want string, from io.Reader) (err error) {
			name, err = files.SavePicked(dir, want, from)
			return err
		})
		return name, err
	})
}

func (s *SpeakService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) { err := f(); return err == nil, err })
}
