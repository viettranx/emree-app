package api

import (
	"context"
	"encoding/base64"

	"localai/internal/agent"
	"localai/internal/export"
	"localai/internal/lang"
	"localai/internal/netgate"
	"localai/internal/pdf"
	"localai/internal/workflows/chat"
)

// ChatService holds conversations. Answers arrive through the events chat.delta and chat.changed.
type ChatService struct{ core *Core }

func NewChatService(c *Core) *ChatService { return &ChatService{c} }

func (s *ChatService) ListSessions(ctx context.Context) Result[[]chat.Session] {
	return with(s.core, "ListSessions", func() ([]chat.Session, error) { return s.core.chat.Sessions(ctx) })
}

func (s *ChatService) GetMessages(ctx context.Context, session string) Result[[]chat.Message] {
	return with(s.core, "GetMessages", func() ([]chat.Message, error) { return s.core.chat.Messages(ctx, session) })
}

// SendMessage stores the message and starts the answer. An empty session starts a new conversation with the assistant bot.
// tokens come from PickFile. In the text "[[file:1]]" stands for the first of them. web is the globe as it is drawn when sending.
func (s *ChatService) SendMessage(ctx context.Context, session, bot, text string, think, web bool, tokens []string) Result[chat.Started] {
	return with(s.core, "SendMessage", func() (chat.Started, error) {
		if session == "" {
			if _, err := s.core.bots.Get(ctx, bot); err != nil {
				return chat.Started{}, err
			}
		}
		list, err := s.core.chosen(tokens)
		if err != nil {
			return chat.Started{}, err
		}
		at, err := s.core.chat.Send(ctx, session, bot, text, think, web, list...)
		if err == nil {
			s.core.sent(tokens)
		}
		return at, err
	})
}

// GetPicture returns a picture of a sent message for the page to show. n counts the files of the message from 0.
func (s *ChatService) GetPicture(ctx context.Context, session string, seq, n int) Result[string] {
	return with(s.core, "GetPicture", func() (string, error) {
		b, err := s.core.chat.Picture(ctx, session, seq, n)
		if err != nil {
			return "", err
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}

// RetryAnswer writes the last answer of a conversation again.
func (s *ChatService) RetryAnswer(ctx context.Context, session string, think bool) Result[chat.Started] {
	return with(s.core, "RetryAnswer", func() (chat.Started, error) { return s.core.chat.Retry(ctx, session, think) })
}

// ContinueAnswer writes the last answer of a conversation on when it was cut off or stopped.
func (s *ChatService) ContinueAnswer(ctx context.Context, session string) Result[chat.Started] {
	return with(s.core, "ContinueAnswer", func() (chat.Started, error) { return s.core.chat.Continue(ctx, session) })
}

const mostToSave = 8 << 20 // bytes

// SaveAnswer writes an answer as a file into a folder the person chooses. kind is "docx", "pdf", "csv" or "md".
// content is Markdown for the last one and otherwise the simple page the answer was drawn as. Data is the name of the file, or empty when the person cancelled.
func (s *ChatService) SaveAnswer(ctx context.Context, name, kind, content string) Result[string] {
	return s.core.save("SaveAnswer", lang.T("Lưu câu trả lời vào thư mục"), func() (string, []byte, error) {
		if len(content) > mostToSave {
			return "", nil, chat.ErrTooBig
		}
		var b []byte
		var err error
		switch kind {
		case "docx":
			b, err = export.Word(content)
		case "csv":
			b, err = export.CSV(content)
		case "pdf":
			b, err = pdf.Maker{}.PDF(ctx, "answer.html", []byte(content))
		case "md":
			b = []byte(content)
		default:
			err = errNoFile
		}
		return name + "." + kind, b, err
	})
}

// StopAnswer keeps what is written so far.
func (s *ChatService) StopAnswer(session string) Result[bool] {
	return with(s.core, "StopAnswer", func() (bool, error) { s.core.chat.Stop(session); return true, nil })
}

func (s *ChatService) RenameSession(ctx context.Context, session, title string) Result[bool] {
	return with(s.core, "RenameSession", func() (bool, error) { return true, s.core.chat.Rename(ctx, session, title) })
}

func (s *ChatService) DeleteSession(ctx context.Context, session string) Result[bool] {
	return with(s.core, "DeleteSession", func() (bool, error) { return true, s.core.chat.Delete(ctx, session) })
}

// AnswerStep answers a step with the state "waiting": "no", "once", or "chat" for the whole conversation, which only steps on the web take.
// seq is the answer and n the step. The same answer then goes on by itself. Data is false when nothing waited for this.
func (s *ChatService) AnswerStep(session string, seq, n int, answer agent.Answer) Result[bool] {
	return with(s.core, "AnswerStep", func() (bool, error) { return s.core.chat.Answer(session, seq, n, answer), nil })
}

// GetWeb tells what a conversation may do on the web. An empty session stands for a new one. Changes come as the event chat.web.
func (s *ChatService) GetWeb(ctx context.Context, session string) Result[chat.WebState] {
	return with(s.core, "GetWeb", func() (chat.WebState, error) {
		if session == "" {
			return chat.WebState{On: s.core.settings.Bool("web.enabled") && s.core.settings.Bool("web.on_in_new_chats"), Sites: []string{}}, nil
		}
		return s.core.chat.Web(ctx, session)
	})
}

// SetWeb switches the globe of a conversation. Off takes back everything that was allowed in it.
func (s *ChatService) SetWeb(ctx context.Context, session string, on bool) Result[bool] {
	return with(s.core, "SetWeb", func() (bool, error) { return true, s.core.chat.SetWeb(ctx, session, on) })
}

// ForgetSite takes back what was allowed for one website in a conversation.
func (s *ChatService) ForgetSite(ctx context.Context, session, host string) Result[bool] {
	return with(s.core, "ForgetSite", func() (bool, error) { return true, s.core.chat.ForgetSite(ctx, session, host) })
}

// OpenSource opens a page that was read for an answer in the browser of the system. There is no call that opens any other address.
func (s *ChatService) OpenSource(ctx context.Context, session string, seq, n int) Result[bool] {
	return with(s.core, "OpenSource", func() (bool, error) {
		from, err := s.core.chat.Source(ctx, session, seq, n)
		if err != nil {
			return false, err
		}
		a, err := netgate.ParseAddress(from.URL)
		if err != nil {
			return false, err
		}
		return true, s.core.System.OpenPage(a.URL)
	})
}

// OpenPath opens a file of a step in the program that the system uses for it.
func (s *ChatService) OpenPath(ctx context.Context, path string) Result[bool] {
	return with(s.core, "OpenPath", func() (bool, error) {
		full, err := agent.FullPath(ctx, s.core.files, path)
		if err != nil {
			return false, err
		}
		return true, s.core.System.OpenFile(full)
	})
}
