package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"path"
	"slices"
	"strings"

	"localai/internal/files"
	"localai/internal/parsers"
)

const maxText = 5 << 20 // bytes of a plain text file

var plainEndings = []string{".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".xml", ".yaml", ".yml", ".log", ".srt", ".vtt", ".ini", ".sql"}

// kind is "docx", "pdf", "xlsx", "html", "picture", "text", or empty for a file that cannot be read.
func kind(name string) string {
	ending := strings.ToLower(path.Ext(name))
	if ending == ".docx" {
		return "docx"
	}
	if f, err := parsers.ReadableFormat(name); err == nil && onlyRead(string(f)) {
		return string(f)
	}
	if slices.Contains(plainEndings, ending) {
		return "text"
	}
	return ""
}

// onlyRead is true for kinds that cannot be written back. Of a web page only what a person sees is read, so its lines are not those of the file.
func onlyRead(kind string) bool {
	return kind == string(parsers.PDF) || kind == string(parsers.XLSX) || kind == string(parsers.HTML) || kind == string(parsers.Picture) && parsers.ReadsScans()
}

// document is a file as numbered lines.
type document struct {
	lines  []string
	blocks []parsers.Line // DOCX: what each line is
	body   []byte
	mark   string // what the file looked like
	// Plain text: how it is written back.
	encoding string
	crlf     []bool // of each line; a file can have both kinds
	ended    bool   // the last line has a line ending
}

func (t *Tools) load(ctx context.Context, p place) (*document, error) {
	return t.loadBy(ctx, t.worker, p)
}

func (t *Tools) loadBy(ctx context.Context, worker *parsers.Worker, p place) (*document, error) {
	what := kind(p.rel)
	if what == "" {
		return nil, no(badFormat, "Chưa đọc được loại tệp này. Chỉ đọc được Word (.docx), Excel (.xlsx), PDF, trang web (.html) và các tệp chữ như .txt, .md, .csv.")
	}
	f, err := t.files.Open(ctx, p.grant, p.rel)
	if err != nil {
		if errors.Is(err, files.ErrBadName) {
			return nil, no(badRequest, "Đây là thư mục, không phải tệp. Hãy dùng list_folder.")
		}
		return nil, err
	}
	defer f.Close()
	most := int64(maxText)
	if what != "text" {
		most = worker.Limits.File
	}
	body, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > most {
		return nil, no(tooBig, "Tệp này quá lớn.")
	}
	return t.parse(ctx, worker, what, body)
}

func (t *Tools) parse(ctx context.Context, worker *parsers.Worker, what string, body []byte) (*document, error) {
	sum := sha256.Sum256(body)
	d := &document{body: body, mark: string(sum[:])}
	if onlyRead(what) {
		text, err := worker.Plain(ctx, parsers.Format(what), body)
		if err != nil {
			return nil, unreadable(ctx, err)
		}
		if text != "" {
			d.lines = strings.Split(text, "\n")
		}
		return d, nil
	}
	if what == "docx" {
		lines, err := worker.Lines(ctx, body)
		if err != nil {
			return nil, unreadable(ctx, err)
		}
		for _, l := range lines {
			d.lines = append(d.lines, strings.Join(strings.FieldsFunc(l.Text, func(r rune) bool { return r == '\n' || r == '\r' }), " "))
			d.blocks = append(d.blocks, l)
		}
		return d, nil
	}
	text, encoding, err := parsers.Decode(body)
	if err != nil {
		return nil, unreadable(ctx, err)
	}
	d.encoding = encoding
	if text == "" {
		return d, nil
	}
	d.ended = strings.HasSuffix(text, "\n")
	d.lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	d.crlf = make([]bool, len(d.lines))
	for i, l := range d.lines {
		d.lines[i], d.crlf[i] = strings.CutSuffix(l, "\r")
	}
	return d, nil
}

func unreadable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch {
	case errors.Is(err, &parsers.Error{Code: parsers.CodeScanned}):
		return no(badFormat, "Tệp này chỉ có ảnh nên trợ lý chưa đọc được. Người dùng có thể gửi ảnh của trang cần hỏi vào trò chuyện.")
	case errors.Is(err, &parsers.Error{Code: parsers.CodeNoWords}):
		return no(badFormat, "Không thấy chữ nào trong ảnh này.")
	case errors.Is(err, &parsers.Error{Code: parsers.CodeBlocks}):
		return no(tooBig, "Tệp này có quá nhiều chữ.")
	}
	return no(badFormat, "Tệp này bị hỏng, có mật khẩu hoặc dùng bảng mã cũ nên không đọc được.")
}

// change is what an edit does: the lines from..to go, and fresh takes their place. from is to+1 when nothing goes.
type change struct {
	from, to int
	fresh    []string
}

// changed returns the bytes of the file with the change.
func (t *Tools) changed(ctx context.Context, d *document, c change) ([]byte, error) {
	if d.blocks == nil {
		many := 0
		for _, x := range d.crlf {
			if x {
				many++
			}
		}
		ending := map[bool]string{true: "\r\n", false: "\n"}
		usual := many*2 > len(d.lines) || many > 0 && len(d.lines) == many+1 && !d.ended
		var b strings.Builder
		old := func(from, to int) { // lines nobody touched keep their own ending
			for i := from; i < to; i++ {
				b.WriteString(d.lines[i] + ending[d.crlf[i] || i == len(d.lines)-1 && !d.ended && usual])
			}
		}
		old(0, c.from-1)
		for _, l := range c.fresh {
			b.WriteString(l + ending[usual])
		}
		old(c.to, len(d.lines))
		text := b.String()
		if !d.ended && len(d.lines) > 0 {
			text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
		}
		if d.encoding != "utf-8" { // the new text may need letters the old encoding does not have
			text = "\ufeff" + text
		}
		return []byte(text), nil
	}
	for _, b := range d.blocks[c.from-1 : c.to] {
		if b.Block < 0 {
			return nil, no(badFormat, "Chưa sửa được hàng của bảng trong tệp Word.")
		}
	}
	var out []parsers.Change
	fresh := c.fresh
	for i := c.from; i <= c.to; i++ {
		x := parsers.Change{Block: d.blocks[i-1].Block, Drop: len(fresh) == 0}
		if len(fresh) > 0 {
			x.Pieces = []parsers.Piece{{Text: bare(fresh[0])}}
			fresh = fresh[1:]
		}
		out = append(out, x)
	}
	if len(fresh) > 0 {
		var added []string
		for _, l := range fresh {
			added = append(added, bare(l))
		}
		switch {
		case len(out) > 0:
			out[len(out)-1].After = added
		case c.to > 0 && d.blocks[c.to-1].Block >= 0:
			out = append(out, parsers.Change{Block: d.blocks[c.to-1].Block, After: added})
		case c.to < len(d.blocks) && d.blocks[c.to].Block >= 0:
			out = append(out, parsers.Change{Block: d.blocks[c.to].Block, Before: added})
		default:
			return nil, no(badFormat, "Chưa thêm được dòng ở chỗ này của tệp Word, vì chỗ này là bảng hoặc tệp đang trống.")
		}
	}
	body, err := t.worker.Write(ctx, parsers.DOCX, d.body, parsers.Edited, out, "")
	if err != nil {
		return nil, unreadable(ctx, err)
	}
	return body, nil
}

// bare takes away the signs that only show a model what a paragraph of a Word file is.
func bare(line string) string {
	line = strings.TrimSpace(line)
	if s := strings.TrimLeft(line, "#"); s != line && strings.HasPrefix(s, " ") {
		line = strings.TrimSpace(s)
	}
	return strings.ReplaceAll(strings.TrimPrefix(line, "- "), "**", "")
}

func fold(s string) string { return parsers.Fold(s) }
