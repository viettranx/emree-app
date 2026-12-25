package chat

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"localai/internal/agent"
	"localai/internal/files"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/netgate"
	"localai/internal/parsers"
	"localai/internal/storage"
	"localai/internal/web"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "worker" { // the test program plays the app that reads pages
		if parsers.RunWorker(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	keyring.MockInit() // never the real keychain
	os.Exit(m.Run())
}

type net struct{ sent []string }

func (n *net) Offline() bool { return false }
func (n *net) Search(context.Context, string, string, map[string]string, []byte) (netgate.Reply, error) {
	n.sent = append(n.sent, "search")
	return netgate.Reply{Status: 200, Body: []byte(`{"results":[{"title":"RTX 5070","url":"https://www.nvidia.com/rtx","content":"card"},{"title":"RTX","url":"https://vi.wikipedia.org/rtx","content":"card"}]}`)}, nil
}
func (n *net) ReadPage(_ context.Context, a netgate.Address) (netgate.Page, error) {
	n.sent = append(n.sent, a.URL)
	long := strings.Repeat("<p>Một đoạn dài chẳng nói gì tới điều người ta hỏi cả đâu.</p>", 1500)
	return netgate.Page{Status: 200, Type: "text/html", Body: []byte("<title>" + a.Host + "</title>" + long + "<p>Bộ nhớ là 12 GB.</p>" + long)}, nil
}

// surfing is a chat with the web and without folders.
func surfing(t *testing.T, m *llmtest.Model, say agent.Answer) (*Chat, *net, *[]WebState) {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n, told := &net{}, &[]WebState{}
	inside := web.New(s.DB, n, func() string { return web.Tavily }, "test")
	worker := &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
	who := func(ctx context.Context, _ string) (Who, error) {
		no := func() bool { return false }
		tools, err := agent.New(ctx, files.New(s.DB, s.Dir), worker, nil, true, &agent.Web{Internet: inside, On: func() bool { return true }, Refuse: no, PageSize: func() int { return 0 }})
		return Who{System: "rules", Tools: tools}, err
	}
	var c *Chat
	c, err = New(t.Context(), s.DB, m, who, func(_ string, data any) {
		switch d := data.(type) {
		case Stepped:
			if d.Step.State == agent.Waiting {
				go c.Answer(d.Session, d.Seq, d.Step.N, say)
			}
		case WebState:
			*told = append(*told, d)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); s.Close() })
	return c, n, told
}

// script lets the model search, read both pages and answer.
func script(r llm.Request) *llm.Call {
	done := 0
	for _, m := range r.Messages {
		if m.Role == "tool" {
			done++
		}
	}
	calls := []llm.Call{{Name: agent.WebSearch, Args: `{"query":"bộ nhớ rtx 5070"}`}, {Name: agent.WebRead, Args: `{"url":"https://www.nvidia.com/rtx"}`}, {Name: agent.WebRead, Args: `{"url":"https://vi.wikipedia.org/rtx"}`}}
	if done == len(calls) {
		return nil
	}
	return &calls[done]
}

func TestAnAnswerFromTheWeb(t *testing.T) {
	plain := func(llm.Request) (string, error) { return strings.Repeat("vâng ", 600), nil }
	m := &llmtest.Model{Size: 8192, Reply: plain}
	c, n, told := surfing(t, m, agent.InChat)
	session := ""
	for range 7 { // earlier talk that fills the window; it needs neither the web nor its room
		at, _ := ask(t, c, session, strings.Repeat("hỏi ", 300))
		session = at.Session
	}
	if len(n.sent) != 0 || len(*told) != 0 {
		t.Fatal("something was sent without a reason", n.sent)
	}
	asked := len(m.Asked)
	m.Call, m.Reply = script, func(llm.Request) (string, error) { return "Có 12 GB [1][3] và `a[7]` [2, 9].", nil }
	at, got := ask(t, c, session, "Bộ nhớ của card RTX 5070 là bao nhiêu?")
	if got.State != Done || got.Code != "" || got.Text != "Có 12 GB [1] và `a[7]` [2]." || len(got.Doubts) != 0 || len(got.Steps) != 3 || got.Steps[0].Reason != agent.ReasonOff || !got.Steps[1].Cut {
		t.Fatalf("%s %s %q %v %+v", got.State, got.Code, got.Text, got.Doubts, got.Steps)
	}
	if len(got.Sources) != 2 || got.Sources[0].Host != "www.nvidia.com" || got.Sources[1].N != 2 {
		t.Errorf("%+v", got.Sources)
	}
	last := m.Asked[len(m.Asked)-1].Messages
	if !slices.ContainsFunc(last, func(m llm.Message) bool {
		return m.Role == "user" && strings.HasPrefix(m.Content, "Bộ nhớ của card")
	}) || !strings.Contains(last[len(last)-1].Content, "Bộ nhớ là 12 GB.") {
		t.Error("the pages pushed out the question or its answer")
	}
	if len(m.Asked[asked].Messages) <= len(last)-6 {
		t.Error("earlier messages were left out before the web was used")
	}
	if len(*told) != 1 || !(*told)[0].On {
		t.Errorf("the globe was not lit: %+v", *told)
	}
	if s, err := c.Source(t.Context(), session, at.Seq, 2); err != nil || s.URL != "https://vi.wikipedia.org/rtx" {
		t.Error(s, err)
	}
	if _, err := c.Source(t.Context(), session, at.Seq, 3); !errors.Is(err, ErrNoSource) {
		t.Error(err)
	}
}

func TestTheGlobeOfAConversation(t *testing.T) {
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Vâng.", nil }}
	c, n, _ := surfing(t, m, agent.No)
	send := func(session, text string, web bool) Started {
		at, err := c.Send(t.Context(), session, "assistant", text, false, web)
		if err != nil {
			t.Fatal(err)
		}
		c.wait()
		return at
	}
	state := func(session string, on bool, sites string) {
		t.Helper()
		if s, err := c.Web(t.Context(), session); err != nil || s.On != on || strings.Join(s.Sites, ",") != sites {
			t.Errorf("%+v %v", s, err)
		}
	}
	m.Call = script
	id := send("", "Bộ nhớ?", true).Session
	state(id, true, "")
	if len(n.sent) != 3 {
		t.Error("the globe did not let it work", n.sent)
	}
	talk := &stored{chat: c, session: id}
	if err := errors.Join(talk.Give(t.Context(), agent.Grant{Site: "a.vn"}), talk.Give(t.Context(), agent.Grant{Site: "b.vn"}), c.ForgetSite(t.Context(), id, "www.a.vn")); err != nil {
		t.Fatal(err)
	}
	state(id, true, "b.vn")
	m.Call = nil
	send(id, "Nữa", false)
	state(id, false, "")
	if err := errors.Join(talk.Give(t.Context(), agent.Grant{Globe: true, AfterFiles: true}), c.SetWeb(t.Context(), id, false), c.SetWeb(t.Context(), id, true)); err != nil {
		t.Fatal(err)
	}
	if r, err := talk.Rights(t.Context()); err != nil || !r.Globe || r.AfterFiles {
		t.Error("switching off did not take everything back", r, err)
	}
	if err := c.SetWeb(t.Context(), "none", true); !errors.Is(err, ErrNoSession) {
		t.Error(err)
	}
	if err := c.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := c.db.QueryRow(`SELECT (SELECT count(*) FROM chat_address) + (SELECT count(*) FROM chat_site)`).Scan(&left); err != nil || left != 0 {
		t.Error("addresses are left", left, err)
	}
}

func TestAddressesOfThePerson(t *testing.T) {
	got := addresses([]Message{
		{Role: "user", Text: "Đọc https://a.vn/x_(y), (http://b.vn/z). rồi c.vn, và trang:https://d.vn/1?b=2.", Files: []File{{Text: "https://file.vn/"}}},
		{Role: "assistant", Text: "https://made.vn/"},
	})
	for text, want := range map[string]bool{"a.vn/x_(y)": true, "b.vn/z": true, "https://c.vn": true, "https://d.vn/1?b=2": true, "file.vn": false, "made.vn": false, "d.vn/1?b=3": false} {
		a, err := netgate.ParseAddress(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got[a.Key]; ok != want {
			t.Errorf("%s: %v", text, got)
		}
	}
	if !usedFiles([]Message{{Files: []File{{}}}}) || !usedFiles([]Message{{Steps: []agent.Step{{Tool: agent.ReadFile, State: agent.Done}}}}) || usedFiles([]Message{{Steps: []agent.Step{{Tool: agent.WebRead, State: agent.Done}, {Tool: agent.ReadFile, State: agent.Failed}}}}) {
		t.Error("it is not known whether files were read")
	}
}

func TestReferences(t *testing.T) {
	two := []agent.Source{{N: 1}, {N: 2}}
	for text, want := range map[string]string{
		"Một [1], hai [2,3], ba [4].":                     "Một [1], hai [2], ba.",
		"xem [1](https://a.vn) và ```\na[5]\n``` hết [5]": "xem [1](https://a.vn) và ```\na[5]\n``` hết",
	} {
		if got := references(text, two); got != want {
			t.Errorf("%q", got)
		}
	}
	if got := (Message{Text: "Một [1].", Sources: two}).past(); got != "Một." {
		t.Error(got)
	}
}

// A small model likes to answer from the short pieces of a search, and to say that it searched when it did not.
func TestASearchLeadsToAPage(t *testing.T) {
	search := &llm.Call{ID: "a", Name: agent.WebSearch, Args: `{"query":"rtx 5070"}`}
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Có 12 GB [1].", nil }}
	m.Call = func(r llm.Request) *llm.Call {
		if r.MustCall { // only because the engine forces it
			return &llm.Call{ID: "b", Name: agent.WebRead, Args: `{"url":"https://www.nvidia.com/rtx"}`}
		}
		if r.Messages[len(r.Messages)-1].Role == "tool" {
			return nil
		}
		return search
	}
	c, _, _ := surfing(t, m, agent.InChat)
	at, got := ask(t, c, "", "RTX 5070 có bao nhiêu bộ nhớ?")
	if len(got.Steps) != 2 || len(got.Sources) != 1 || got.Text != "Có 12 GB [1]." || got.Code != "" || m.Asked[len(m.Asked)-1].MustCall {
		t.Fatalf("%+v", got)
	}

	// The next question still knows the pages, and nothing that was made up passes for a source.
	m.Call, m.Reply = nil, func(llm.Request) (string, error) {
		return "Em đã tìm kiếm chi tiết hơn. Bộ nhớ là GDDR7 [1].", nil
	}
	_, got = ask(t, c, at.Session, "Nói kỹ hơn đi")
	sent := m.Asked[len(m.Asked)-1].Messages
	if len(sent) != 6 || len(sent[2].Calls) != 1 || sent[3].Role != "tool" || !strings.Contains(sent[3].Content, "2. RTX\n   https://vi.wikipedia.org/rtx") {
		t.Errorf("%+v", sent)
	}
	if got.Code != NotSearched || strings.Contains(got.Text, "[1]") {
		t.Errorf("%s %q", got.Code, got.Text)
	}
}

func TestASearchIsNotPretended(t *testing.T) {
	m := &llmtest.Model{Size: 8192}
	m.Reply = func(r llm.Request) (string, error) {
		if r.Messages[len(r.Messages)-1].Role == "tool" {
			return "Có 12 GB [1].", nil
		}
		return "Em đã tìm kiếm trên web. Bộ nhớ là 99 GB.", nil
	}
	m.Call = func(r llm.Request) *llm.Call {
		switch {
		case !r.MustCall:
			return nil
		case r.Messages[len(r.Messages)-1].Role == "tool":
			return &llm.Call{ID: "b", Name: agent.WebRead, Args: `{"url":"https://www.nvidia.com/rtx"}`}
		}
		return &llm.Call{ID: "a", Name: agent.WebSearch, Args: `{"query":"rtx 5070"}`}
	}
	c, _, _ := surfing(t, m, agent.InChat)
	for question, asked := range map[string]int{"RTX 5070 có bao nhiêu bộ nhớ?": 4, "Tìm giúp RTX 5070 trên web": 3} {
		at, err := c.Send(t.Context(), "", "assistant", question, false, true)
		if err != nil {
			t.Fatal(err)
		}
		c.wait()
		m.Asked = m.Asked[max(0, len(m.Asked)-asked):]
		list, _ := c.Messages(t.Context(), at.Session)
		if got := list[1]; got.State != Done || got.Text != "Có 12 GB [1]." || got.Code != "" || len(got.Steps) != 2 || got.Steps[0].Text != "" || len(m.Asked) != asked || m.Asked[0].MustCall == (asked == 4) {
			t.Fatalf("%s: %+v", question, got)
		}
	}
}

func TestAskingForTheWeb(t *testing.T) {
	found := Message{Role: "assistant", Steps: []agent.Step{{Tool: agent.WebSearch}}}
	for text, want := range map[string][2]bool{ // alone, and two answers after pages were found
		"Tìm giúp anh giá thép trên mạng":         {true, true},
		"ủa em fetch chi tiết 1 cái trong đó thử": {false, true},
		"mở cái số 2 xem":                         {false, true},
		"Viết bài về kinh doanh trên mạng":        {false, false},
		"Giải thích mạng nơ-ron":                  {false, false},
		"Cảm ơn em":                               {false, false},
	} {
		q := Message{Role: "user", Text: text}
		if got := [2]bool{asksForWeb([]Message{q}), asksForWeb([]Message{{Role: "user"}, found, {Role: "user"}, {Role: "assistant"}, q})}; got != want {
			t.Error(text, got)
		}
	}
}

func TestARefusalIsNotAskedAgain(t *testing.T) {
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Vâng.", nil }}
	m.Call = func(r llm.Request) *llm.Call {
		if r.MustCall {
			t.Error("the model was forced on after a no")
		}
		if r.Messages[len(r.Messages)-1].Role == "tool" {
			return nil
		}
		return &llm.Call{ID: "a", Name: agent.WebSearch, Args: `{"query":"rtx"}`}
	}
	c, n, _ := surfing(t, m, agent.No)
	if _, got := ask(t, c, "", "Tìm giúp"); len(got.Steps) != 1 || got.Steps[0].State != agent.Denied || len(n.sent) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestSayingItSearched(t *testing.T) {
	for text, want := range map[string]bool{
		"Em đã tìm kiếm chi tiết hơn về chủ đề này.":       true,
		"Dạ, mình vừa tra cứu xong ạ.":                     true,
		"Các nhà khoa học đã tìm thấy một loài mới.":       false,
		"Em đã tìm được một vài tài liệu khá hữu ích.":     true,
		"Em đã tìm thấy ba lỗi chính tả trong đoạn này.":   false,
		"Em đã tìm hiểu nhu cầu của khách, thư như sau:":   false,
		strings.Repeat("Một câu. ", 60) + "Em đã tìm kiếm": false,
	} {
		if saysItSearched(text) != want {
			t.Error(text)
		}
	}
}
