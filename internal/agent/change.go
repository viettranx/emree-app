package agent

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/parsers"
)

const around = 3 // lines shown beside a change

func (t *Tools) edit(ctx context.Context, a args, s *Step, show func(), ask Ask) (string, error) {
	p, err := t.place(ctx, a, s, show)
	if err != nil {
		return "", err
	}
	if !p.write {
		return "", no(readOnly, "Thư mục này chỉ được đọc.")
	}
	if onlyRead(kind(p.rel)) {
		return "", no(badFormat, "KHÔNG sửa được: app chỉ đọc được tệp PDF, Excel, trang web và ảnh. Tệp vẫn y như cũ. Hãy dừng lại và trả lời ngắn: tệp chưa đổi, người dùng cần tự mở tệp ra sửa, ở ô hoặc chỗ nào, thành gì. Không chép lại nội dung tệp.")
	}
	d, err := t.again(ctx, p, t.seen[p.shown()])
	if err != nil {
		return "", err
	}
	c, err := wanted(a, len(d.lines))
	if err != nil {
		return "", err
	}
	old := d.lines[c.from-1 : c.to]
	if slices.Equal(old, c.fresh) {
		return "", no(badRequest, "Chữ mới giống hệt chữ đang có. Tệp không đổi.")
	}
	body, err := t.changed(ctx, d, c) // before asking: a change that cannot be made is not worth a question
	if err != nil {
		return "", err
	}
	s.From, s.To, s.Total = c.from, c.to, len(d.lines)
	s.LosesLook = d.blocks != nil && slices.ContainsFunc(d.blocks[c.from-1:c.to], func(l parsers.Line) bool { return l.Rich })
	s.Before, s.After = strings.Join(old, "\n"), strings.Join(c.fresh, "\n")
	if err := agreed(ask); err != nil {
		return "", err
	}
	if _, err := t.again(ctx, p, d.mark); err != nil { // the person may have worked on the file before answering
		return "", err
	}
	// From here on nothing may stop half way.
	ctx = context.WithoutCancel(ctx)
	if err := t.files.Replace(ctx, p.grant, p.rel, bytes.NewReader(body)); err != nil {
		return "", err
	}
	clear(t.called)
	delete(t.seen, p.shown())
	now, err := t.parse(ctx, t.worker, kind(p.rel), body)
	if err != nil || len(now.lines) == 0 {
		return lang.T("Đã sửa tệp “%s”.", p.shown()), nil
	}
	t.seen[p.shown()] = now.mark
	first := min(max(c.from-around, 1), len(now.lines))
	text, _ := numbered(now.lines, first, min(c.from+len(c.fresh)-1+around, len(now.lines)), t.most/2)
	return lang.T("Đã sửa tệp “%s”, bây giờ có %d dòng. Số dòng có thể đã đổi, đây là chỗ vừa sửa:", p.shown(), len(now.lines)) + "\n<tai_lieu>\n" + text + "</tai_lieu>", nil
}

// again reads a file and refuses when it is not what the model or the person saw.
func (t *Tools) again(ctx context.Context, p place, mark string) (*document, error) {
	ctx, cancel := context.WithTimeout(ctx, toolTime)
	defer cancel()
	d, err := t.load(ctx, p)
	if err != nil {
		return nil, err
	}
	if mark == "" {
		return nil, no(stale, "Phải đọc tệp này bằng read_file trước rồi mới sửa được.")
	}
	if d.mark != mark {
		return nil, no(stale, "Tệp vừa bị thay đổi ở nơi khác. Hãy đọc lại rồi mới sửa.")
	}
	return d, nil
}

func agreed(ask Ask) error {
	a, err := ask()
	if err == nil && a != Once {
		err = errDenied
	}
	return err
}

// wanted reads which lines the model means.
func wanted(a args, total int) (change, error) {
	text := strings.ReplaceAll(a.text("new_text"), "\r\n", "\n")
	if len(text) > maxNew {
		return change{}, no(tooBig, "Đoạn mới quá dài. Hãy sửa từng phần.")
	}
	fresh := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	from, replace := a.line("from_line")
	if replace && from > 0 {
		to, ok := a.line("to_line")
		if !ok || to == 0 {
			to = from
		}
		if to < from || to > total {
			return change{}, no(badRequest, "Số dòng sai. Tệp có %d dòng.", total)
		}
		if text == "" {
			fresh = nil
		}
		return change{from, to, unnumbered(fresh, from)}, nil
	}
	after, ok := a.line("insert_after_line")
	if !ok {
		return change{}, no(badRequest, "Cần from_line và to_line, hoặc insert_after_line.")
	}
	after = min(after, total)
	return change{after + 1, after, unnumbered(fresh, after+1)}, nil
}

var number = regexp.MustCompile(`^(\d+): ?`)

// unnumbered takes away the line numbers that small models copy from what they read. Lines that only look like it stay as they are.
func unnumbered(lines []string, first int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		m := number.FindStringSubmatch(l)
		if m == nil || m[1] != strconv.Itoa(first+i) {
			return lines
		}
		out[i] = l[len(m[0]):]
	}
	return out
}

func (t *Tools) create(ctx context.Context, a args, s *Step, show func(), ask Ask) (string, error) {
	p, err := t.place(ctx, a, s, show)
	if err != nil {
		return "", err
	}
	if !p.write {
		return "", no(readOnly, "Thư mục này chỉ được đọc.")
	}
	if p.rel == "." {
		return "", no(badRequest, "Thiếu tên tệp.")
	}
	name, err := files.CleanName(path.Base(p.rel)) // the person must see the name the file really gets
	if err != nil {
		return "", no(badRequest, "Tên tệp này không dùng được.")
	}
	if path.Ext(name) == "" {
		name += ".docx"
	}
	p.rel = path.Join(path.Dir(p.rel), name)
	s.Path = p.shown()
	ending := strings.ToLower(path.Ext(name))
	if !slices.Contains([]string{".docx", ".txt", ".md", ".csv"}, ending) {
		return "", no(badFormat, "Chỉ tạo được tệp .docx, .txt, .md hoặc .csv.")
	}
	text := strings.TrimRight(strings.ReplaceAll(a.text("content"), "\r\n", "\n"), "\n")
	if strings.TrimSpace(text) == "" {
		return "", no(badRequest, "Thiếu nội dung.")
	}
	if len(text) > maxNew {
		return "", no(tooBig, "Nội dung quá dài. Hãy chia thành nhiều tệp.")
	}
	if err := t.free(ctx, p); err != nil {
		return "", err
	}
	if _, err := t.files.ReadDir(ctx, p.grant, path.Dir(p.rel)); err != nil {
		return "", no(notFound, "Chưa có thư mục con này. Hãy tạo tệp trong thư mục đang có.")
	}
	body := []byte(text + "\n")
	switch ending {
	case ".docx":
		if body, err = parsers.NewDOCX(text); err != nil {
			return "", err
		}
	case ".csv":
		body = append([]byte("\ufeff"), body...) // without it Excel shows Vietnamese as nonsense
	}
	s.From, s.After = 1, text
	s.To = strings.Count(text, "\n") + 1
	s.Total = s.To
	if err := agreed(ask); err != nil {
		return "", err
	}
	made, err := t.files.Create(context.WithoutCancel(ctx), p.grant, p.rel, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	clear(t.called)
	p.rel = strings.ReplaceAll(made, `\`, "/")
	s.Path = p.shown()
	return lang.T("Đã tạo tệp “%s”.", s.Path), nil
}

// free makes sure that a new file does not mean an existing one, which a model would lose the content of.
func (t *Tools) free(ctx context.Context, p place) error {
	f, err := t.files.Open(ctx, p.grant, p.rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		f.Close()
	} else if !errors.Is(err, files.ErrBadName) {
		return err
	}
	return no(exists, "Đã có “%s” rồi. Muốn đổi nội dung thì đọc rồi dùng edit_file, muốn tạo mới thì đặt tên khác.", p.shown())
}
