package api

import (
	"bytes"
	"context"
	"errors"
	"io"

	"localai/internal/agent"
	"localai/internal/bots"
	"localai/internal/clock"
	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/workflows/chat"
)

// BotsService holds the assistants and the templates they are made from. After a change the event bots.changed is sent.
type BotsService struct{ core *Core }

func NewBotsService(c *Core) *BotsService { return &BotsService{c} }

// whoAnswers describes an assistant to the chat. An unknown one is replaced by the one of the app, so that an old conversation still works.
func (c *Core) whoAnswers(ctx context.Context, id string) (chat.Who, error) {
	b, err := c.bots.Get(ctx, id)
	if errors.Is(err, bots.ErrNoBot) {
		b, err = c.bots.Get(ctx, bots.BuiltIn)
	}
	if err != nil {
		return chat.Who{}, err
	}
	return c.who(ctx, b)
}

func (c *Core) who(ctx context.Context, b bots.Bot) (chat.Who, error) {
	tools, can, err := c.tools(ctx, b)
	return chat.Who{System: b.Prompt(clock.Now(), can), Model: b.Model, Tools: tools, Steps: c.settings.Int("agent.max_steps")}, err
}

// tools gives an assistant what it may do in the allowed folders and on the web, and the words that tell it so. The words are empty when there is neither.
// One that may not use files gets no web either: it is only there to talk, and can only look at the clock.
func (c *Core) tools(ctx context.Context, b bots.Bot) (*agent.Tools, bots.Abilities, error) {
	if b.Access != bots.Read && b.Access != bots.Write {
		return agent.Bare(), bots.Abilities{}, nil
	}
	worker, err := c.newWorker()
	if err != nil {
		return nil, bots.Abilities{}, err
	}
	worker.Limits.Text = maxChatText
	worker.See = nil // the model of the chat waits for the answer, and the engine has room for one
	internet := c.internet()
	t, err := agent.New(ctx, c.files, worker, b.Folders, b.Access == bots.Write, internet)
	if err != nil {
		return nil, bots.Abilities{}, err
	}
	return t, bots.Abilities{Tools: t.About(ctx), Web: internet != nil}, nil
}

// changed tells every open screen to load the assistants again.
func changed[T any](c *Core, r Result[T]) Result[T] {
	if r.OK {
		c.emit("bots.changed", nil)
	}
	return r
}

func (s *BotsService) ListBots(ctx context.Context) Result[[]bots.Bot] {
	return with(s.core, "ListBots", func() ([]bots.Bot, error) { return s.core.bots.List(ctx) })
}

// SaveBot changes an assistant, or makes a new one when its id is empty.
func (s *BotsService) SaveBot(ctx context.Context, bot bots.Bot) Result[bots.Bot] {
	return changed(s.core, with(s.core, "SaveBot", func() (bots.Bot, error) { return s.core.bots.Save(ctx, bot) }))
}

func (s *BotsService) CopyBot(ctx context.Context, id string) Result[bots.Bot] {
	return changed(s.core, with(s.core, "CopyBot", func() (bots.Bot, error) { return s.core.bots.Copy(ctx, id) }))
}

// ResetBuiltIn gives the assistant of the app its first text back.
func (s *BotsService) ResetBuiltIn(ctx context.Context) Result[bots.Bot] {
	return changed(s.core, with(s.core, "ResetBuiltIn", func() (bots.Bot, error) { return s.core.bots.Reset(ctx) }))
}

// DeleteBot removes an assistant. Its conversations go to the assistant of the app when keepChats is true, and are deleted otherwise.
func (s *BotsService) DeleteBot(ctx context.Context, id string, keepChats bool) Result[bool] {
	return changed(s.core, with(s.core, "DeleteBot", func() (bool, error) {
		s.core.chat.StopBot(ctx, id)
		return true, s.core.bots.Delete(ctx, id, keepChats)
	}))
}

// PreviewPrompt returns the instructions a model would get for this assistant, saved or not.
func (s *BotsService) PreviewPrompt(ctx context.Context, bot bots.Bot) Result[[]bots.Part] {
	return with(s.core, "PreviewPrompt", func() ([]bots.Part, error) {
		_, can, err := s.core.tools(ctx, bot)
		return bot.Parts(can), err
	})
}

// TryBot lets an assistant that is not saved yet answer. Nothing is stored. The pieces come as chat.delta with key as the session,
// ChatService.StopAnswer(key) ends it, and the answer to this call is the whole text.
func (s *BotsService) TryBot(ctx context.Context, key string, bot bots.Bot, turns []chat.Turn) Result[chat.Message] {
	return with(s.core, "TryBot", func() (chat.Message, error) {
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		w, err := s.core.who(ctx, bot)
		if err != nil {
			return chat.Message{}, err
		}
		return s.core.chat.Try(ctx, key, w, turns)
	})
}

func (s *BotsService) ListTemplates(ctx context.Context) Result[[]bots.Template] {
	return with(s.core, "ListTemplates", func() ([]bots.Template, error) { return s.core.bots.Templates(ctx) })
}

// SaveTemplate changes a template, or makes a new one when its id is empty. Assistants that exist keep their text.
func (s *BotsService) SaveTemplate(ctx context.Context, template bots.Template) Result[bots.Template] {
	return changed(s.core, with(s.core, "SaveTemplate", func() (bots.Template, error) { return s.core.bots.SaveTemplate(ctx, template) }))
}

// DropTemplate deletes one the person wrote, or brings the first text back of one that comes with the app.
func (s *BotsService) DropTemplate(ctx context.Context, id string) Result[bool] {
	return changed(s.core, with(s.core, "DropTemplate", func() (bool, error) { return true, s.core.bots.DropTemplate(ctx, id) }))
}

// ExportBot writes an assistant into a folder the person chooses. Data is the name of the file, or empty when the person cancelled.
func (s *BotsService) ExportBot(ctx context.Context, id string) Result[string] {
	dir, err := s.core.pick(lang.T("Chọn nơi lưu trợ lý"))
	return with(s.core, "ExportBot", func() (string, error) {
		if err != nil || dir == "" {
			return "", err
		}
		b, err := s.core.bots.Get(ctx, id)
		if err != nil {
			return "", err
		}
		data, err := b.Export()
		if err != nil {
			return "", err
		}
		return files.SavePicked(dir, b.Name+".json", bytes.NewReader(data))
	})
}

// ImportBot reads an assistant from a file the person chooses. It is not saved yet. Data is nil when the person cancelled.
func (s *BotsService) ImportBot() Result[*bots.Bot] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn tệp trợ lý"), lang.T("Trợ lý"), "*.json")
	}
	return with(s.core, "ImportBot", func() (*bots.Bot, error) {
		if err != nil || path == "" {
			return nil, err
		}
		f, err := files.OpenPicked(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, bots.MaxFile+1))
		if err != nil {
			return nil, files.ErrUnavailable
		}
		b, err := bots.Import(data)
		return &b, err
	})
}
