package reports

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"localai/internal/lang"
	"localai/internal/report"
)

const (
	builtin  = "builtin"
	mine     = "mine"
	imported = "imported"
	anyTable = "bang-bat-ky"

	longestName = 120
	mostOwn     = 200
)

// The areas of the library with the templates of the app in their order.
var areas = []struct {
	id, name  string
	templates []string
}{
	{"sales", "Bán hàng", []string{"kinh-doanh", "san-pham", "khach-hang"}},
	{"money", "Tiền", []string{"cong-no", "tai-chinh", "ngan-sach"}},
	{"people", "Con người và công việc", []string{"cong-viec", "cham-cong-luong", "bien-ban-hop"}},
	{"other", "Kho, quảng cáo và bảng khác", []string{"ton-kho", "quang-cao", anyTable}},
}

func areaOf(id string) string {
	for _, a := range areas {
		if slices.Contains(a.templates, id) {
			return a.id
		}
	}
	return "other"
}

// kept is a template as the desk knows it: of the app or of the person.
type kept struct {
	report.Template
	source   string
	baseBody string
}

func (k kept) card() Card {
	c := Card{ID: k.ID, Name: k.Name, About: k.About, Icon: k.Icon, Area: areaOf(k.ID), Needs: list(k.Needs), Wants: list(k.Wants), Source: k.source, News: []string{}}
	if k.source == builtin {
		return c
	}
	if c.Area = "other"; k.Base != "" {
		if base, ok := report.Find(k.Base); ok {
			c.Area, c.Base, c.BaseName = areaOf(k.Base), k.Base, base.Name
			now, _ := report.Original(k.Base)
			c.BaseChanged = k.baseBody != "" && k.baseBody != body(now)
			if was, err := report.Decode([]byte(k.baseBody)); c.BaseChanged && err == nil {
				for i, s := range now.Blocks {
					if s.Title != "" && !slices.ContainsFunc(was.Blocks, func(x report.Step) bool { return x.Title == s.Title && x.Kind == s.Kind }) {
						c.News = append(c.News, report.Read(base, nil, "").TitleOf(base.Blocks[i]))
					}
				}
			}
		}
	}
	return c
}

func body(t report.Template) string { b, _ := json.Marshal(t); return string(b) }

// bodyOf is the body of a template of the app as it is in its file. A copy keeps it to see later whether that one was changed: it must not
// depend on the language, or another language would look like a change.
func bodyOf(id string) string { t, _ := report.Original(id); return body(t) }

// Templates returns the library.
func (d *Desk) Templates(ctx context.Context) (Library, error) {
	out := Library{Mine: []Card{}}
	for _, a := range areas {
		area := Area{ID: a.id, Name: lang.T(a.name), Templates: []Card{}}
		for _, id := range a.templates {
			if t, ok := report.Find(id); ok {
				area.Templates = append(area.Templates, kept{Template: t, source: builtin}.card())
			}
		}
		out.Areas = append(out.Areas, area)
	}
	own, err := d.owned(ctx)
	for _, k := range own {
		out.Mine = append(out.Mine, k.card())
	}
	return out, err
}

// owned returns the templates of the person, the newest first. One that can no longer be read is left out.
func (d *Desk) owned(ctx context.Context) ([]kept, error) {
	rows, err := d.o.DB.QueryContext(ctx, `SELECT id, source, name, base, base_body, body FROM report_template ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []kept
	for rows.Next() {
		if k, err := scan(rows.Scan); err == nil {
			out = append(out, k)
		} else if !errors.Is(err, report.ErrTemplate) && !errors.Is(err, report.ErrNewer) {
			return nil, err
		}
	}
	return out, rows.Err()
}

func scan(from func(...any) error) (kept, error) {
	var k kept
	var id, name, base, raw string
	if err := from(&id, &k.source, &name, &base, &k.baseBody, &raw); err != nil {
		return k, err
	}
	t, err := report.Decode([]byte(raw))
	t.ID, t.Name, t.Base = id, name, base
	k.Template = t
	return k, err
}

func (d *Desk) find(ctx context.Context, id string) (kept, error) {
	if t, ok := report.Find(id); ok {
		return kept{Template: t, source: builtin}, nil
	}
	k, err := scan(d.o.DB.QueryRowContext(ctx, `SELECT id, source, name, base, base_body, body FROM report_template WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, report.ErrTemplate) || errors.Is(err, report.ErrNewer) {
		return k, ErrGone
	}
	return k, err
}

// Find returns a template of the app or of the person for a workflow.
func (d *Desk) Find(ctx context.Context, id string) (report.Template, error) {
	k, err := d.find(ctx, id)
	return k.Template, err
}

// add stores a new template of the person.
func (d *Desk) add(ctx context.Context, k kept) (kept, error) {
	var n int
	if err := d.o.DB.QueryRowContext(ctx, `SELECT count(*) FROM report_template`).Scan(&n); err != nil {
		return k, err
	}
	if n >= mostOwn {
		return k, ErrMany
	}
	k.ID = "own-" + strings.ToLower(rand.Text())
	raw, err := report.Encode(k.Template)
	if err != nil {
		return k, err
	}
	now := d.o.Now().UnixMilli()
	_, err = d.o.DB.ExecContext(ctx, `INSERT INTO report_template (id, source, name, base, base_body, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		k.ID, k.source, k.Name, k.Base, k.baseBody, string(raw), now, now)
	return k, err
}

func (d *Desk) store(ctx context.Context, k kept) error {
	raw, err := report.Encode(k.Template)
	if err != nil {
		return err
	}
	res, err := d.o.DB.ExecContext(ctx, `UPDATE report_template SET name = ?, base_body = ?, body = ?, updated_at = ? WHERE id = ?`, k.Name, k.baseBody, string(raw), d.o.Now().UnixMilli(), k.ID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrGone
	}
	return nil
}

// copyOf makes a template of the person from another one. It is not stored yet.
func copyOf(k kept) kept {
	if k.source == builtin {
		k.baseBody, k.Base = bodyOf(k.ID), k.ID
	}
	k.source, k.Template = mine, k.Editable()
	return k
}

// Copy makes a template of the person from any other one.
func (d *Desk) Copy(ctx context.Context, id string) (Card, error) {
	k, err := d.find(ctx, id)
	if err != nil {
		return Card{}, err
	}
	k = copyOf(k)
	if k.Name, err = d.freeName(ctx, k.Name); err != nil {
		return Card{}, err
	}
	k, err = d.add(ctx, k)
	return k.card(), err
}

// freeName adds what tells a copy from the others.
func (d *Desk) freeName(ctx context.Context, name string) (string, error) {
	own, err := d.owned(ctx)
	if err != nil {
		return "", err
	}
	taken := func(s string) bool {
		return slices.ContainsFunc(own, func(k kept) bool { return k.Name == s }) || slices.ContainsFunc(report.Templates(), func(t report.Template) bool { return t.Name == s })
	}
	if r := []rune(name); len(r) > longestName-20 {
		name = string(r[:longestName-20])
	}
	out := lang.T("%s (bản của tôi)", name)
	for n := 2; taken(out); n++ {
		out = lang.T("%s (bản của tôi %d)", name, n)
	}
	return out, nil
}

// Rename gives a template of the person another name.
func (d *Desk) Rename(ctx context.Context, id, name string) (Card, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > longestName {
		return Card{}, ErrName
	}
	k, err := d.own(ctx, id)
	if err != nil {
		return Card{}, err
	}
	k.Name = name
	return k.card(), d.store(ctx, k)
}

func (d *Desk) own(ctx context.Context, id string) (kept, error) {
	k, err := d.find(ctx, id)
	if err == nil && k.source == builtin {
		err = ErrBuiltIn
	}
	return k, err
}

// Delete takes a template of the person away.
func (d *Desk) Delete(ctx context.Context, id string) error {
	if _, ok := report.Find(id); ok {
		return ErrBuiltIn
	}
	res, err := d.o.DB.ExecContext(ctx, `DELETE FROM report_template WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrGone
	}
	return nil
}

// Restore makes a copy like the template of the app it came from, as that one is today. Its name stays.
func (d *Desk) Restore(ctx context.Context, id string) (Card, error) {
	k, err := d.own(ctx, id)
	if err != nil {
		return Card{}, err
	}
	base, ok := report.Find(k.Base)
	if !ok {
		return Card{}, ErrNoBase
	}
	fresh := copyOf(kept{Template: base, source: builtin})
	fresh.ID, fresh.Name, fresh.source = k.ID, k.Name, k.source
	return fresh.card(), d.store(ctx, fresh)
}

// Export returns a template as a file for others, with a name for it.
func (d *Desk) Export(ctx context.Context, id string) (name string, file []byte, err error) {
	k, err := d.find(ctx, id)
	if err != nil {
		return "", nil, err
	}
	b, err := report.Encode(k.Template)
	return fileName(k.Name) + ".report.json", append(b, '\n'), err
}

// Import keeps a template from a file. It may come from a stranger: it is checked as a whole or not kept at all.
func (d *Desk) Import(ctx context.Context, file []byte) (Card, error) {
	t, err := report.Decode(file)
	if err != nil {
		return Card{}, err
	}
	k, err := d.keepForeign(ctx, t)
	return k.card(), err
}

func (d *Desk) keepForeign(ctx context.Context, t report.Template) (kept, error) {
	k := kept{Template: t.Editable(), source: imported}
	if _, ok := report.Find(t.Base); ok {
		k.baseBody = bodyOf(t.Base)
	} else if _, ok := report.Find(t.ID); ok {
		k.Base, k.baseBody = t.ID, bodyOf(t.ID)
	} else {
		k.Base = ""
	}
	if k.Name = strings.Join(strings.Fields(k.Name), " "); utf8.RuneCountInString(k.Name) > longestName {
		k.Name = string([]rune(k.Name)[:longestName])
	}
	return d.add(ctx, k)
}

func fileName(s string) string {
	s = strings.NewReplacer("/", "-", `\`, "-").Replace(s)
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	if strings.Trim(s, " .") == "" {
		return lang.T("Báo cáo")
	}
	return s
}
