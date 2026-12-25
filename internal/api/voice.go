package api

import (
	"context"
	"encoding/base64"
	"time"

	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/workflows/dictate"
)

// VoiceService turns speech into text. The page records, because the system asks the person for the microphone there.
type VoiceService struct{ core *Core }

func NewVoiceService(c *Core) *VoiceService { return &VoiceService{c} }

// Prepare loads the model that hears, while the person begins to speak. openedMS is how long the microphone took to open.
func (s *VoiceService) Prepare(ctx context.Context, openedMS int) Result[bool] {
	return with(s.core, "Prepare", func() (bool, error) {
		s.core.log.Info("voice.opened", logging.Took("open", time.Duration(openedMS)*time.Millisecond))
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		err := dictate.Prepare(ctx, s.core.first())
		return err == nil, err
	})
}

// Hear returns the words in a piece of sound: 16-bit samples, 16000 a second, as base64. Empty means that nobody spoke.
func (s *VoiceService) Hear(ctx context.Context, sound string) Result[string] {
	return with(s.core, "Hear", func() (string, error) {
		raw, err := base64.StdEncoding.DecodeString(sound)
		if err != nil {
			return "", dictate.ErrSound
		}
		// Only how long and how loud it is, never the words: it tells a weak microphone from a model that hears badly.
		length, loudest := dictate.Measure(raw)
		s.core.log.Info("voice.heard", logging.Took("sound", length), logging.Num("loudest", int64(loudest)))
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		return dictate.Hear(ctx, s.core.first(), raw)
	})
}

// openEar lets a speech model hear when no model of the chat can.
// Unlike a recording it stays beside the chat model whenever there is room: the two take turns and never work at once.
func (c *Core) openEar() {
	c.ear = dictate.NewEar(dictate.EarOptions{
		Models: c.engines,
		Choose: func(ctx context.Context) (string, error) {
			l, err := c.models.Ear(ctx)
			return l.Model, err
		},
		Open: func(ctx context.Context) (dictate.Engine, error) {
			l, err := c.models.Ear(ctx)
			if err != nil {
				return nil, err
			}
			if !c.models.Beside(ctx, llm.Chat, l.Need) {
				c.engines.Rest()
			}
			e, err := c.openSpeech(ctx, l)
			if err != nil {
				return nil, err // not e: a nil engine in an interface is not nil
			}
			return e, nil
		},
		Beside: func(ctx context.Context, role llm.Role) bool {
			l, err := c.models.Ear(ctx)
			return err == nil && c.models.Beside(ctx, role, l.Need)
		},
		Idle: func() time.Duration { return time.Duration(c.settings.Int("engine.idle_unload_minutes")) * time.Minute },
	})
}

// whileListening also ends when the app closes, which must not wait for a model that is still loading.
func (c *Core) whileListening(ctx context.Context) (context.Context, func()) {
	ctx, stop := context.WithCancel(ctx)
	forget := context.AfterFunc(c.listening, stop)
	return ctx, func() { forget(); stop() }
}
