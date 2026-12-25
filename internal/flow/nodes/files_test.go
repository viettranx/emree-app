package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/parsers"
	"localai/internal/workflows/translate"
)

func (b bench) file(name string, content []byte) string {
	b.t.Helper()
	f, err := b.Import(b.t.Context(), name, bytes.NewReader(content), int64(len(content)))
	if err != nil {
		b.t.Fatal(err)
	}
	raw, _ := json.Marshal(f)
	return string(raw)
}

func (b bench) made(run, node string) (string, []byte) {
	b.t.Helper()
	res, err := b.Outputs(b.t.Context(), run, node)
	if err != nil {
		b.t.Fatal(err)
	}
	list := res[flow.ResultPort].Files()
	if len(list) != 1 {
		b.t.Fatalf("%+v", res)
	}
	f, err := b.File(list[0])
	if err != nil {
		b.t.Fatal(err)
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		b.t.Fatal(err)
	}
	return list[0].Name, content
}

const inF = `{"id":"f","type":"in.file@1","params":{"types":["word","pdf","excel","csv","text"]}},`

func TestReadAndWriteADocument(t *testing.T) {
	b := start(t)
	doc := "# Biên bản\n\nChào anh.\n\n| Tên | Tiền |\n|---|---|\n| An | 1.250.000 |\n| Bình | 20.000 |\n\n- việc một"
	word, err := parsers.NewDOCX(doc)
	if err != nil {
		t.Fatal(err)
	}
	nodes := inF + `{"id":"r","type":"doc.read@1"},{"id":"i","type":"flow.item@1"},{"id":"n","type":"flow.value@1","params":{"value":"12/2026"}},
		{"id":"w","type":"doc.write@1","params":{"format":"FORMAT","title":[{"text":"Tháng "},{"var":"v_m"}]}},` + showZ
	wires := []string{"f.f>r.f", "r.b>i.a", "r.t>w.t", "i.o>w.b", "n.o>w.v_m", "w.f>z.v"}
	form := `{"f":` + b.file("bien-ban.docx", word) + `}`
	run := b.begin(form, strings.ReplaceAll(nodes, "FORMAT", "md"), wires...)
	b.until(run, "done")
	name, text := b.made(run, "z")
	if name != "Tháng 12-2026.md" || !strings.HasPrefix(string(text), "# Tháng 12/2026\n\n# Biên bản\nChào anh.") || !strings.HasSuffix(string(text), "| Tên | Tiền |\n| --- | --- |\n| An | 1.250.000 |\n| Bình | 20.000 |\n") {
		t.Errorf("%s\n%s", name, text)
	}
	run = b.begin(form, strings.ReplaceAll(nodes, "FORMAT", "docx"), wires...)
	b.until(run, "done")
	name, again := b.made(run, "z")
	w := &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
	if plain, err := w.Plain(t.Context(), parsers.DOCX, again); err != nil || name != "Tháng 12-2026.docx" || strings.Count(plain, "| An | 1.250.000 |") != 2 {
		t.Error(name, plain, err)
	}
}

func TestPagesOfAPDF(t *testing.T) {
	text := "[Trang 1/3]\n# Một\n- a\n[Trang 2/3]\nHai\n[Trang 3/3]\n| x | y |\n| 1 | 2 |"
	r := fakeReader(text)
	d := docRead(r)
	d.Type = "read.pdf"
	b := start(t, d)
	run := b.begin(`{"f":`+b.file("a.pdf", []byte("x"))+`}`, inF+`{"id":"r","type":"read.pdf@1","params":{"what":["text","pages","tables"],"to":2,"structure":false}},`+showZ+`,{"id":"y","type":"out.show@1"},{"id":"x","type":"out.show@1"}`,
		"f.f>r.f", "r.p>z.v", "r.t>y.v", "r.b>x.v")
	b.until(run, "done")
	if got := b.shows(run, "z") + b.shows(run, "y") + b.shows(run, "x"); got != "[Một\na|Hai]Một\na\n\nHai[]" {
		t.Error(got)
	}
}

type fakeReader string

func (f fakeReader) Plain(context.Context, parsers.Format, []byte) (string, error) {
	return string(f), nil
}
func (f fakeReader) Sheets(context.Context, []byte) ([]parsers.Sheet, error) { return nil, nil }

func TestExcelThroughTheTableNodes(t *testing.T) {
	b := start(t)
	excel, err := parsers.NewXLSX([]parsers.NewSheet{{Name: "Tháng 11", Head: []string{"Ngày", "Khách", "Tiền"}, Rows: [][]any{{"2026-11-02", "An", 15000.0}}},
		{Name: "Tháng 12", Head: []string{"Ngày", "Khách", "Tiền"}, Rows: [][]any{{"2026-12-02", "An", 5000.0}, {"2026-12-03", "=Bình", 1.0}}}}, parsers.SheetStyle{})
	if err != nil {
		t.Fatal(err)
	}
	form := `{"f":` + b.file("ban hang.xlsx", excel) + `}`
	nodes := inF + `{"id":"r","type":"table.read@1","params":{"sheet":"all"}},{"id":"g","type":"table.group@1","params":{"by":["khách"],"sums":[{"op":"sum","column":"tiền","name":"Tổng"}]}},{"id":"w","type":"table.write@1","params":{"format":"FORMAT","sheet":[{"text":"Khách"}]}},` + showZ
	wires := []string{"f.f>r.f", "r.b>g.b", "g.o>w.b_1", "w.f>z.v"}
	run := b.begin(form, strings.ReplaceAll(nodes, "FORMAT", "csv"), wires...)
	b.until(run, "done")
	if name, got := b.made(run, "z"); name != "Khách.csv" || string(got) != "\uFEFFKhách,Tổng\nAn,20000\n'=Bình,1\n" {
		t.Errorf("%s %q", name, got)
	}
	run = b.begin(form, strings.ReplaceAll(nodes, "FORMAT", "xlsx"), wires...)
	b.until(run, "done")
	name, got := b.made(run, "z")
	w := &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
	sheets, err := w.Sheets(t.Context(), got)
	if err != nil || name != "Khách.xlsx" || len(sheets) != 1 || sheets[0].Name != "Khách" || len(sheets[0].Rows) != 3 || sheets[0].Rows[2].Cells[0] != "=Bình" {
		t.Errorf("%s %+v %v", name, sheets, err)
	}
}

func TestFilesThatAreRefused(t *testing.T) {
	b := start(t)
	list := func(params string) string { return `{"id":"f","type":"in.files@1","params":` + params + `},` + showZ }
	text, word := b.file("a.txt", []byte("chữ")), b.file("b.docx", []byte("PK"))
	for _, c := range []struct{ name, nodes, form, code string }{
		{"kind", list(`{}`), `[` + text + `]`, "file_kind"},
		{"number", list(`{"max":1}`), `[` + word + `,` + word + `]`, "files_many"},
		{"nothing", list(`{}`), `[]`, "form_missing"},
		{"a path", list(`{}`), `["/etc/hosts"]`, "file_gone"},
	} {
		w, err := b.Create(t.Context(), graph(t, c.nodes, "f.f>z.v"), flow.Imported)
		if err != nil {
			t.Fatal(err)
		}
		_, problems, err := b.Start(t.Context(), w.ID, flow.StartOptions{Form: map[string]json.RawMessage{"f": json.RawMessage(c.form)}})
		if !errors.Is(err, flow.ErrProblems) || len(problems) != 1 || problems[0].Code != c.code {
			t.Error(c.name, problems, err)
		}
	}
	// A damaged file fails with the words of the reader.
	run := b.begin(`{"f":`+word+`}`, `{"id":"f","type":"in.file@1"},{"id":"r","type":"doc.read@1"},`+showZ, "f.f>r.f", "r.t>z.v")
	v := b.ends(run, "failed")
	if len(v.Errors) != 1 || v.Errors[0].Code != parsers.CodeDamaged {
		t.Errorf("%+v", v.Errors)
	}
}

type fakeTranslator struct {
	asked []translate.Piece
	model string
	err   error
}

func (f *fakeTranslator) TranslatePiece(ctx context.Context, p translate.Piece, on func(float64)) (translate.PieceResult, error) {
	f.asked, f.model = append(f.asked, p), llm.Preferred(ctx)
	if err := p.Keep("k", []byte(`{"a":1}`)); err != nil {
		return translate.PieceResult{}, err
	}
	on(1)
	r := translate.PieceResult{Text: "dịch: " + p.Text, Total: 2, Failed: 1}
	if p.File != nil {
		r.File = append([]byte("dịch: "), p.File...)
	}
	return r, f.err
}

func TestTranslate(t *testing.T) {
	f := &fakeTranslator{}
	b := start(t, WithTranslation(f)...)
	node := `{"id":"d","type":"doc.translate@1","params":{"model":"m1","target":"en","look":"bilingual","terms":[{"from":"kho","to":"warehouse"},{"from":"x","to":""}]}},` + showZ
	run := b.begin(`{"f":`+b.file("thu.md", []byte("chào"))+`}`, inF+node, "f.f>d.t", "d.o>z.v")
	b.until(run, "done")
	if name, got := b.made(run, "z"); name != "thu (en).md" || string(got) != "dịch: chào" {
		t.Error(name, string(got))
	}
	if p := f.asked[0]; f.model != "m1" || p.Mode != parsers.Bilingual || p.Format != parsers.MD || p.Source != "" || p.Target != "en" || len(p.Terms) != 1 || p.Terms[0].Target != "warehouse" {
		t.Errorf("%+v", p)
	}
	text := `{"id":"a","type":"in.text@1"},`
	run = b.begin(`{"a":"chào"}`, text+node, "a.t>d.t", "d.o>z.v")
	if b.until(run, "done"); b.shows(run, "z") != "dịch: chào" {
		t.Error(b.shows(run, "z"))
	}
	f.err = translate.ErrSameLanguage
	run = b.begin(`{"a":"hello"}`, text+node, "a.t>d.t", "d.o>z.v")
	if b.until(run, "done"); b.shows(run, "z") != "hello" {
		t.Error("a text in the wanted language was not handed on")
	}
	// A PDF can be read but not written.
	f.err = nil
	run = b.begin(`{"f":`+b.file("a.pdf", []byte("x"))+`}`, inF+node, "f.f>d.t", "d.o>z.v")
	if v := b.ends(run, "failed"); v.Errors[0].Code != "file_format" {
		t.Errorf("%+v", v.Errors)
	}
}
