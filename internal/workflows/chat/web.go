package chat

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/agent"
	"localai/internal/lang"
	"localai/internal/netgate"
	"localai/internal/web"
)

// WebState is what a conversation may do on the web, as the page draws it. It is also the event chat.web.
type WebState struct {
	Session string   `json:"session"`
	On      bool     `json:"on"`
	Sites   []string `json:"sites"` // allowed for this conversation only
}

// ErrNoSource means that an answer has no such source.
var ErrNoSource = errors.New("no such source")

func (c *Chat) rights(ctx context.Context, session string) (agent.Rights, error) {
	r := agent.Rights{Sites: []string{}}
	err := c.db.QueryRowContext(ctx, `SELECT web_on, web_after_files FROM chat_session WHERE id = ?`, session).Scan(&r.Globe, &r.AfterFiles)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNoSession
	}
	if err != nil {
		return r, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT host FROM chat_site WHERE session_id = ? ORDER BY host`, session)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var host string
		if err := rows.Scan(&host); err != nil {
			return r, err
		}
		r.Sites = append(r.Sites, host)
	}
	return r, rows.Err()
}

// Web tells what a conversation may do on the web.
func (c *Chat) Web(ctx context.Context, session string) (WebState, error) {
	r, err := c.rights(ctx, session)
	return WebState{session, r.Globe, r.Sites}, err
}

// SetWeb switches the globe of a conversation. Off takes back everything that was allowed in it.
func (c *Chat) SetWeb(ctx context.Context, session string, on bool) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, `UPDATE chat_session SET web_on = ?, web_after_files = (? AND web_after_files) WHERE id = ?`, on, on, session)); err != nil {
		return err
	}
	if !on {
		if _, err := tx.ExecContext(ctx, `DELETE FROM chat_site WHERE session_id = ?`, session); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return c.tellWeb(ctx, session)
}

// setGlobe brings the globe to where the person sees it when sending. When it already stands there nothing changes: websites that were allowed
// one by one with the globe off stay allowed.
func setGlobe(ctx context.Context, tx *sql.Tx, session string, on bool) error {
	res, err := tx.ExecContext(ctx, `UPDATE chat_session SET web_on = ?, web_after_files = 0 WHERE id = ? AND web_on <> ?`, on, session, on)
	if err != nil || on {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM chat_site WHERE session_id = ?`, session)
	return err
}

// ForgetSite takes back what was allowed for one website in a conversation.
func (c *Chat) ForgetSite(ctx context.Context, session, host string) error {
	if err := c.exists(ctx, session); err != nil {
		return err
	}
	if _, err := c.db.ExecContext(ctx, `DELETE FROM chat_site WHERE session_id = ? AND host IN (?, ?)`, session, host, web.Twin(host)); err != nil {
		return err
	}
	return c.tellWeb(ctx, session)
}

func (c *Chat) tellWeb(ctx context.Context, session string) error {
	s, err := c.Web(ctx, session)
	if err == nil {
		c.emit("chat.web", s)
	}
	return err
}

// Source returns a page that was read for an answer. n counts from 1.
func (c *Chat) Source(ctx context.Context, session string, seq, n int) (agent.Source, error) {
	list, err := c.Messages(ctx, session)
	if err != nil {
		return agent.Source{}, err
	}
	for _, m := range list {
		for _, s := range m.Sources {
			if m.Seq == seq && s.N == n {
				return s, nil
			}
		}
	}
	return agent.Source{}, ErrNoSource
}

// stored is the conversation of an answer, as the tools see it.
type stored struct {
	chat      *Chat
	session   string
	written   map[string]string // addresses in the messages of the person
	usedFiles bool
}

func (t *stored) Rights(ctx context.Context) (agent.Rights, error) {
	r, err := t.chat.rights(ctx, t.session)
	r.UsedFiles = t.usedFiles
	return r, err
}

func (t *stored) Give(ctx context.Context, g agent.Grant) error {
	db := t.chat.db
	if g.Globe {
		if _, err := db.ExecContext(ctx, `UPDATE chat_session SET web_on = 1, web_after_files = max(web_after_files, ?) WHERE id = ?`, g.AfterFiles, t.session); err != nil {
			return err
		}
	}
	if g.Site != "" {
		if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO chat_site (session_id, host) VALUES (?, ?)`, t.session, g.Site); err != nil {
			return err
		}
	}
	return t.chat.tellWeb(ctx, t.session)
}

func (t *stored) Known(ctx context.Context, key string) (string, bool, error) {
	if u, ok := t.written[key]; ok {
		return u, true, nil
	}
	var u string
	err := t.chat.db.QueryRowContext(ctx, `SELECT url FROM chat_address WHERE session_id = ? AND key = ?`, t.session, key).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return u, err == nil, err
}

func (t *stored) Learn(ctx context.Context, list []netgate.Address) error {
	tx, err := t.chat.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, a := range list {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO chat_address (session_id, key, url) VALUES (?, ?, ?)`, t.session, a.Key, a.URL); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// passing is the conversation of an answer that is not stored. What is allowed in it ends with the answer.
type passing struct {
	rights agent.Rights
	known  map[string]string
}

func (t *passing) Rights(context.Context) (agent.Rights, error) { return t.rights, nil }

func (t *passing) Give(_ context.Context, g agent.Grant) error {
	t.rights.Globe, t.rights.AfterFiles = t.rights.Globe || g.Globe, t.rights.AfterFiles || g.AfterFiles
	if g.Site != "" {
		t.rights.Sites = append(t.rights.Sites, g.Site)
	}
	return nil
}

func (t *passing) Known(_ context.Context, key string) (string, bool, error) {
	u, ok := t.known[key]
	return u, ok, nil
}

func (t *passing) Learn(_ context.Context, list []netgate.Address) error {
	for _, a := range list {
		t.known[a.Key] = a.URL
	}
	return nil
}

var pieceOfText = regexp.MustCompile("[^\\s<>\"“”`]+")

// addresses finds the web addresses that the person wrote. The texts of attached files are not looked at.
func addresses(history []Message) map[string]string {
	out := map[string]string{}
	add := func(text string) {
		if a, err := netgate.ParseAddress(text); err == nil {
			out[a.Key] = a.URL
		}
	}
	for _, m := range history {
		if m.Role != "user" {
			continue
		}
		for _, p := range pieceOfText.FindAllString(m.Text, -1) {
			if i := strings.Index(p, "http"); i > 0 { // "(https://…" and "trang:https://…"
				p = p[i:]
			}
			if !strings.Contains(p, ".") {
				continue
			}
			add(p) // signs at the end can belong to the address or to the sentence
			add(strings.TrimRight(p, ".,;:!?…"))
			add(strings.Trim(p, ".,;:!?…()[]{}'"))
		}
	}
	return out
}

func usedFiles(history []Message) bool {
	return slices.ContainsFunc(history, func(m Message) bool {
		return len(m.Files) > 0 || slices.ContainsFunc(m.Steps, func(s agent.Step) bool { return s.State == agent.Done && agent.OnFiles(s.Tool) })
	})
}

var (
	reference = regexp.MustCompile(`[ \t]?\[\d{1,2}(?:\s*,\s*\d{1,2})*\]`)
	numeral   = regexp.MustCompile(`\d+`)
	codePart  = regexp.MustCompile("(?s)```.*?(?:```|$)|`[^`\n]*`")
)

// Only the beginning counts, and only words about itself: further down it may be a story or a letter that the person asked for.
var searched = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:em|mình|tôi|tớ)\s+(?:cũng\s+)?(?:đã|vừa|mới)\s+(?:tìm kiếm|tìm trên|tra cứu|tra trên|đọc trang|(?:tìm được|tìm thấy)\s+(?:\S+\s+){0,4}?(?:trang|nguồn|kết quả|thông tin|bài viết|tài liệu))(?:[^\p{L}]|$)`)

// The same in English, which is only looked for while the app speaks English.
var searchedInEnglish = regexp.MustCompile(`(?i)(?:^|[^\p{L}])I(?:\s+have|['’]ve)?\s+(?:(?:just|also|already|now)\s+)?(?:searched|looked\s+(?:\S+\s+)?up|looked\s+(?:online|on the web)|checked\s+(?:online|the web|the internet)|browsed|read the page|found\s+(?:\S+\s+){0,4}?(?:pages?|sources?|results?|articles?|websites?))(?:[^\p{L}]|$)`)

func saysItSearched(text string) bool {
	text = web.Short(strings.TrimSpace(text), 300)
	return searched.MatchString(text) || lang.IsEnglish() && searchedInEnglish.MatchString(text)
}

var (
	wantsWeb           = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:tìm|tra|search|kiểm tra|xem|coi|đọc)(?:[^\p{L}][^.?!\n]{0,60})?\s(?:trên|lên|qua|từ)\s+(?:web|mạng|internet|google)(?:[^\p{L}]|$)`)
	wantsWebInEnglish  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:search|look|find|check|google|browse|read)(?:[^\p{L}][^.?!\n]{0,60})?\s(?:online|(?:on|in|from|through|over)\s+(?:the\s+)?(?:web|internet|google)|the\s+(?:web|internet))(?:[^\p{L}]|$)`)
	wantsPageInEnglish = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:fetch|open|read|show|look at|check)\s(?:[^.?!\n]{0,40}\s)?(?:page|link|site|website|article|source|result|one|number \d+)(?:[^\p{L}]|$)`)

	wantsPage = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:fetch|mở|đọc|xem)\s(?:[^.?!\n]{0,40}\s)?(?:trang|link|cái|bài|nguồn|số \d+)(?:[^\p{L}]|$)`)
)

// asksForWeb says whether the last message of history asks for the web in so many words, or for a page that one of the two answers before it found.
func asksForWeb(history []Message) bool {
	last := len(history) - 1
	found := slices.ContainsFunc(history[max(0, last-3):last], func(m Message) bool { return slices.ContainsFunc(m.Steps, onWeb) })
	text := history[last].Text
	if lang.IsEnglish() && (wantsWebInEnglish.MatchString(text) || found && wantsPageInEnglish.MatchString(text)) {
		return true
	}
	return wantsWeb.MatchString(text) || found && wantsPage.MatchString(text)
}

// references keeps only those numbers of sources that exist, written as [1][2]. Code and links stay as they are.
func references(text string, sources []agent.Source) string {
	outside := func(s string) string {
		var b strings.Builder
		last := 0
		for _, at := range reference.FindAllStringIndex(s, -1) {
			b.WriteString(s[last:at[0]])
			last = at[1]
			if strings.HasPrefix(s[at[1]:], "(") {
				b.WriteString(s[at[0]:at[1]])
				continue
			}
			found := s[at[0]:at[1]]
			kept := ""
			for _, n := range numeral.FindAllString(found, -1) {
				if slices.ContainsFunc(sources, func(x agent.Source) bool { return strconv.Itoa(x.N) == n }) {
					kept += "[" + n + "]"
				}
			}
			if kept != "" {
				kept = found[:strings.IndexByte(found, '[')] + kept
			}
			b.WriteString(kept)
		}
		return b.String() + s[last:]
	}
	var b strings.Builder
	last := 0
	for _, at := range codePart.FindAllStringIndex(text, -1) {
		b.WriteString(outside(text[last:at[0]]) + text[at[0]:at[1]])
		last = at[1]
	}
	return b.String() + outside(text[last:])
}
