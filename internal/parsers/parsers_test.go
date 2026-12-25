package parsers

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/unicode/norm"
)

// The test program plays the worker when it is started with one of these words.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "worker":
			if RunWorker(os.Stdin, os.Stdout) != nil {
				os.Exit(1)
			}
			return
		case "hang":
			time.Sleep(time.Minute)
			return
		case "crash":
			panic("bad file")
		}
	}
	os.Exit(m.Run())
}

func worker(word string) *Worker {
	return &Worker{Program: os.Args[0], Args: []string{word}, Limits: DefaultLimits}
}

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

const ns = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`

func docx(t *testing.T, body string, more map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	add := func(name, text string) {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(f, text)
	}
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`
	for name, text := range more {
		kind := strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(name, "word/"), ".xml"), "0123456789")
		types += `<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.` + kind + `+xml"/>`
		add(name, text)
	}
	add("[Content_Types].xml", types+`</Types>`)
	add("word/document.xml", `<?xml version="1.0"?><w:document `+ns+`><w:body>`+body+`</w:body></w:document>`)
	add("word/styles.xml", "<styles/>")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func part(t *testing.T, file []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	for d := xml.NewDecoder(bytes.NewReader(b)); ; {
		if _, err := d.Token(); err == io.EOF {
			return string(b)
		} else if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, b)
		}
	}
}

const sample = `<w:p w:rsidR="1"><w:pPr><w:pStyle w:val="Heading1"/><w:numPr><w:numId w:val="3"/></w:numPr></w:pPr><w:r><w:t>Contract</w:t></w:r></w:p>` +
	`<w:p><w:pPr><w:jc w:val="both"/></w:pPr><w:bookmarkStart w:id="0" w:name="a"/><w:r><w:t xml:space="preserve">Pay </w:t></w:r><w:r><w:rPr><w:lang w:val="en"/></w:rPr><w:t xml:space="preserve">the </w:t></w:r>` +
	`<w:r><w:rPr><w:b/></w:rPr><w:t>full</w:t></w:r><w:r><w:t xml:space="preserve"> price at </w:t></w:r><w:hyperlink r:id="rId5"><w:r><w:rPr><w:u/></w:rPr><w:t>our site</w:t></w:r></w:hyperlink>` +
	`<w:r><w:footnoteReference w:id="2"/></w:r><w:r><w:t xml:space="preserve"> before </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>7</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r><w:r><w:t>.</w:t></w:r><w:bookmarkEnd w:id="0"/></w:p>` +
	`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Name</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>12</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
	`<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:txbxContent><w:p><w:r><w:t>In a box</w:t></w:r></w:p></w:txbxContent></mc:Choice></mc:AlternateContent></w:r><w:r><w:t>Beside it</w:t></w:r></w:p>`

func notes() map[string]string {
	return map[string]string{"word/footnotes.xml": `<w:footnotes ` + ns + `><w:footnote w:id="2"><w:p><w:r><w:footnoteRef/></w:r><w:r><w:t xml:space="preserve"> Taxes too</w:t></w:r></w:p></w:footnote></w:footnotes>`}
}

func TestDOCX(t *testing.T) {
	ctx, w := context.Background(), worker("worker")
	file := docx(t, sample, notes())
	d, err := w.Read(ctx, DOCX, file)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, b := range d.Blocks {
		texts = append(texts, b.Text())
	}
	if got := strings.Join(texts, "|"); got != "Contract|Pay the full price at our site  before  .|Name|12|In a box|Beside it|Taxes too" {
		t.Fatal(got)
	}
	want := []Piece{{Text: "Pay the "}, {Text: "full", Mark: 1}, {Text: " price at "}, {Text: "our site", Mark: 2, Link: true}, {Mark: 3, Atom: true}, {Text: " before "}, {Mark: 4, Atom: true}, {Text: "."}}
	for i, p := range d.Blocks[1].Pieces {
		if p != want[i] {
			t.Fatalf("piece %d is %+v", i, p)
		}
	}
	changes := []Change{
		{Block: 0, Pieces: []Piece{{Text: "Hợp đồng"}}},
		// The model may move the marks. The page number is lost and must come back.
		{Block: 1, Pieces: []Piece{{Text: "tại trang", Mark: 2}, {Mark: 3, Atom: true}, {Text: " trả < & "}, {Text: "đủ", Mark: 1}}},
		{Block: 2, Failed: true},
		{Block: 4, Pieces: []Piece{{Text: "Trong hộp"}}},
		{Block: 5, Pieces: []Piece{{Text: "Bên cạnh"}}},
		{Block: 6, Pieces: []Piece{{Text: "Cả thuế"}}},
	}
	out, err := w.Write(ctx, DOCX, file, Translated, changes, "[?]")
	if err != nil {
		t.Fatal(err)
	}
	x := part(t, out, "word/document.xml")
	for _, s := range []string{
		`<w:pStyle w:val="Heading1"/>`, `<w:t xml:space="preserve">Hợp đồng</w:t>`,
		`<w:hyperlink r:id="rId5"><w:r><w:rPr><w:u/></w:rPr><w:t xml:space="preserve">tại trang</w:t></w:r></w:hyperlink><w:r><w:footnoteReference w:id="2"/></w:r>`,
		`<w:rPr><w:b/></w:rPr><w:t xml:space="preserve">đủ</w:t>`, ` trả &lt; &amp; `, `<w:instrText> PAGE </w:instrText>`, `<w:bookmarkEnd w:id="0"/></w:p>`,
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:rPr><w:highlight w:val="yellow"/></w:rPr><w:t xml:space="preserve">[?] </w:t></w:r><w:r><w:t>Name</w:t></w:r></w:p>`,
		`<w:txbxContent><w:p><w:r><w:t xml:space="preserve">Trong hộp</w:t></w:r></w:p></w:txbxContent>`, `Bên cạnh`,
	} {
		if !strings.Contains(x, s) {
			t.Errorf("missing %s in\n%s", s, x)
		}
	}
	if n := part(t, out, "word/footnotes.xml"); !strings.Contains(n, `<w:footnoteRef/></w:r><w:r><w:t xml:space="preserve"> </w:t></w:r><w:r><w:t xml:space="preserve">Cả thuế</w:t>`) {
		t.Error(n)
	}
	if part(t, out, "word/styles.xml") != "<styles/>" {
		t.Error("another part was changed")
	}

	out, err = w.Write(ctx, DOCX, file, Bilingual, changes, "[?]")
	if err != nil {
		t.Fatal(err)
	}
	x = part(t, out, "word/document.xml")
	if strings.Count(x, "footnoteReference") != 1 || strings.Count(x, "txbxContent>") != 2 || strings.Count(x, "w:name=\"a\"") != 1 {
		t.Error("something that may exist once was copied", x)
	}
	if !strings.Contains(x, `<w:t>Contract</w:t></w:r></w:p><w:p><w:pPr><w:pStyle w:val="Heading1"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="0"/></w:numPr></w:pPr><w:r><w:t xml:space="preserve">Hợp đồng`) {
		t.Error(x)
	}
	if again, err := w.Read(ctx, DOCX, out); err != nil || len(again.Blocks) != len(d.Blocks)+6 {
		t.Error(len(again.Blocks), err)
	}
}

func TestTypedListMarkStaysOutside(t *testing.T) {
	d, err := openDOCX(docx(t, `<w:p><w:r><w:t>1.</w:t></w:r><w:r><w:tab/></w:r><w:r><w:t>First</w:t></w:r></w:p>`, nil), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := d.read(); len(b) != 1 || len(b[0].Pieces) != 1 || b[0].Text() != "First" {
		t.Fatalf("%+v", b)
	}
	out, err := d.write(Translated, []Change{{Pieces: []Piece{{Text: "Một"}}}}, "", DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if x := part(t, out, "word/document.xml"); !strings.Contains(x, `1.</w:t></w:r><w:r><w:tab/></w:r><w:r><w:t xml:space="preserve">Một`) {
		t.Error(x)
	}
}

func TestIDsStayUnique(t *testing.T) {
	run := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	date := `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> DATE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` + run("1/1/2026") + `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	for _, around := range [][2]string{{`<w:sdt><w:sdtPr><w:id w:val="7"/></w:sdtPr><w:sdtContent>`, `</w:sdtContent></w:sdt>`}, {`<w:ins w:id="7" w:author="a">`, `</w:ins>`}} {
		file := docx(t, `<w:p>`+run("Date: ")+around[0]+run("signed on ")+date+around[1]+run(" thanks")+`</w:p>`, nil)
		d, err := openDOCX(file, DefaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := d.read()
		same := []Change{{Pieces: b[0].Pieces}}
		moved := []Change{{Pieces: append([]Piece{b[0].Pieces[2]}, b[0].Pieces[0], b[0].Pieces[1])}} // the date is no longer beside its text
		for i, c := range [][]Change{same, moved} {
			for _, mode := range []Mode{Translated, Bilingual} {
				d, _ := openDOCX(file, DefaultLimits)
				out, err := d.write(mode, c, "", DefaultLimits)
				if err != nil {
					t.Fatal(i, mode, err)
				}
				if x := part(t, out, "word/document.xml"); strings.Count(x, around[0]) != 1 {
					t.Error(i, mode, x)
				}
			}
		}
	}
}

func TestNotes(t *testing.T) {
	run := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	body := `<w:p><w:bookmarkStart w:id="1" w:name="_Toc1"/>` + run("Heading") + `<w:bookmarkEnd w:id="1"/></w:p>` +
		`<w:p>` + run("Pay ") + `<w:bookmarkStart w:id="2" w:name="amount"/>` + run("100 USD") + `<w:bookmarkEnd w:id="2"/>` + run(" now") + `</w:p>` +
		`<w:p>` + run("Price ") + `<w:del w:id="3"><w:r><w:delText>100</w:delText></w:r></w:del>` + run("200 USD") + `</w:p>`
	d, err := openDOCX(docx(t, body, map[string]string{"word/comments.xml": `<w:comments ` + ns + `/>`}), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if _, notes := d.read(); !slices.Equal(notes, []Note{{NoteNotRead, "comments"}, {NoteBookmarks, "1"}, {NoteDeletions, "1"}}) {
		t.Errorf("%+v", notes)
	}
}

func TestLinkFieldAndSplitField(t *testing.T) {
	fld := func(k string) string { return `<w:r><w:fldChar w:fldCharType="` + k + `"/></w:r>` }
	body := `<w:p><w:r><w:t xml:space="preserve">See </w:t></w:r>` + fld("begin") + `<w:r><w:instrText> HYPERLINK "http://a.vn" </w:instrText></w:r>` + fld("separate") + `<w:r><w:t>this page</w:t></w:r>` + fld("end") + `<w:r><w:t xml:space="preserve"> now please</w:t></w:r></w:p>` +
		`<w:p>` + fld("begin") + `<w:r><w:instrText>TOC</w:instrText></w:r>` + fld("separate") + `<w:r><w:t>Chapter one</w:t></w:r></w:p><w:p><w:r><w:t>Chapter two</w:t></w:r>` + fld("end") + `</w:p>`
	d, err := openDOCX(docx(t, body, nil), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := d.read()
	if len(b) != 3 || len(b[0].Pieces) != 3 || b[0].Pieces[1].Text != "this page" || b[1].Text() != "Chapter one" {
		t.Fatalf("%+v", b)
	}
	out, err := d.write(Translated, []Change{{Block: 0, Pieces: []Piece{{Text: "trang này", Mark: 1}, {Text: " nhé"}}}, {Block: 1, Pieces: []Piece{{Text: "Chương một"}}}}, "", DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	x := part(t, out, "word/document.xml")
	if strings.Count(x, `"begin"`) != 2 || strings.Count(x, `"end"`) != 2 || !strings.Contains(x, fld("separate")+`<w:r><w:t xml:space="preserve">trang này</w:t></w:r>`+fld("end")) ||
		!strings.Contains(x, `<w:p>`+fld("begin")+`<w:r><w:instrText>TOC</w:instrText></w:r>`+fld("separate")+`<w:r><w:t xml:space="preserve">Chương một`) {
		t.Error(x)
	}
}

func TestBadFilesAreRefused(t *testing.T) {
	ctx, w := context.Background(), worker("worker")
	deep := strings.Repeat("<w:sdt>", 300) + strings.Repeat("</w:sdt>", 300)
	bomb := docx(t, strings.Repeat(" ", int(DefaultLimits.Part)+10), nil)
	entity := docx(t, "", map[string]string{"word/footnotes.xml": `<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]><a>&x;</a>`})
	for name, c := range map[string]struct {
		f    Format
		file []byte
		code string
	}{
		"bomb":      {DOCX, bomb, CodeExpanded},
		"deep":      {DOCX, docx(t, deep, nil), CodeDepth},
		"entity":    {DOCX, entity, CodeDoctype},
		"broken":    {DOCX, docx(t, "<w:p>", nil), CodeDamaged},
		"no zip":    {DOCX, []byte("hello"), CodeDamaged},
		"password":  {DOCX, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1}, CodeLocked},
		"tcvn3":     {TXT, []byte("C\xe9ng ho\xb5 x\xb7 h\xe9i ch\xf1 ngh\xdca Vi\xd6t Nam \xae\xb8 \xb8"), CodeOldViet},
		"vni":       {TXT, []byte("Coäng hoøa xaõ hoäi chuû nghóa Vieät Nam ñoäc laäp"), ""},
		"gbk":       {TXT, encoded(t, simplifiedchinese.GBK, "甲方应在合同签订后三十日内向乙方支付全部货款。本合同一式两份。"), CodeEncoding},
		"shift-jis": {TXT, encoded(t, japanese.ShiftJIS, "本契約は、甲と乙との間で締結されるものとする。支払いは月末までに行うものとします。"), CodeEncoding},
		"euc-kr":    {TXT, encoded(t, korean.EUCKR, "본 계약은 양 당사자 간에 체결되며 대금은 월말까지 지급한다."), CodeEncoding},
	} {
		if name == "vni" {
			c.file, _ = charmap.Windows1252.NewEncoder().Bytes(c.file)
			c.code = CodeOldViet
		}
		if _, err := w.Read(ctx, c.f, c.file); code(err) != c.code {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func encoded(t *testing.T, e encoding.Encoding, s string) []byte {
	t.Helper()
	b, err := e.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWorkerLimits(t *testing.T) {
	ctx := context.Background()
	w := worker("hang")
	w.Limits.Time = 100*time.Millisecond - time.Second // the parent waits one second longer than the limit
	if _, err := w.Read(ctx, TXT, []byte("a")); code(err) != CodeTime {
		t.Error(err)
	}
	if _, err := worker("crash").Read(ctx, TXT, []byte("a")); code(err) != CodeCrashed {
		t.Error(err)
	}
	w = worker("worker")
	w.Limits.Memory = 24 << 20
	if _, err := w.Read(ctx, TXT, bytes.Repeat([]byte("word word\n"), 900_000)); code(err) != CodeMemory {
		t.Error(err)
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := worker("hang").Read(stop, TXT, nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestEncodings(t *testing.T) {
	text := "Cộng hoà xã hội chủ nghĩa Việt Nam, độc lập, tự do"
	old, err := charmap.Windows1258.NewEncoder().String(cp1258(text))
	if err != nil {
		t.Fatal(err)
	}
	wide := []byte{0xFF, 0xFE}
	for _, r := range text {
		wide = append(wide, byte(r), byte(r>>8))
	}
	for name, b := range map[string][]byte{"windows-1258": []byte(old), "utf-16": wide, "utf-8": []byte(text), "utf-8-bom": append(bytes.Clone(bom), text...)} {
		if got, enc, err := decode(b); err != nil || got != text || enc != name {
			t.Errorf("%s: %q %s %v", name, got, enc, err)
		}
	}
	if s, _, err := decode(wide[2:]); err != nil || s != text {
		t.Error("utf-16 without a mark", s, err)
	}
}

// cp1258 splits only the tone marks off, as Windows does.
func cp1258(s string) string {
	var b strings.Builder
	for _, r := range s {
		d := []rune(norm.NFD.String(string(r)))
		tone := -1
		for i, m := range d {
			if strings.ContainsRune("\u0300\u0301\u0303\u0309\u0323", m) {
				tone = i
			}
		}
		if tone < 0 {
			b.WriteRune(r)
			continue
		}
		mark := d[tone]
		b.WriteString(norm.NFC.String(string(append(d[:tone:tone], d[tone+1:]...))))
		b.WriteRune(mark)
	}
	return b.String()
}

func TestMarkdown(t *testing.T) {
	src := "---\ntitle: x\n---\n# Bigger *one*\n\nA line that\ngoes **on `x=1`** [here](http://a.b/c_(d)).\n\n- [ ] do it\n  again\n- two\n\n```go\ncode()\n```\n\n> said she\n\n| A | b\\|c |\n|---|---|\n| 1 | d |\n\n<div>\nraw\n</div>\n\nEnd\n===\n"
	d := readMD(src)
	var got []string
	for _, b := range d.blocks() {
		got = append(got, string(b.Kind)+":"+b.Text())
	}
	want := "heading:Bigger one|paragraph:A line that goes on `x=1` here.|list:do it again|list:two|paragraph:said she|cell:A|cell:b\\|c|cell:1|cell:d|heading:End"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("\n%s\n%s", s, want)
	}
	same := make([]Change, len(d.paras))
	for i, p := range d.paras {
		same[i] = Change{Block: i, Pieces: p.block}
	}
	out, err := d.write(Translated, same, "")
	if err != nil || out != strings.Replace(strings.Replace(src, "that\ngoes", "that goes", 1), "it\n  again", "it again", 1) {
		t.Fatal(err, out)
	}
	out, _ = d.write(Bilingual, []Change{{Block: 0, Pieces: []Piece{{Text: "To"}}}, {Block: 1, Pieces: []Piece{{Text: "1. x"}}}, {Block: 3, Pieces: []Piece{{Text: "hai"}}}, {Block: 4, Failed: true}, {Block: 5, Pieces: []Piece{{Text: "x|y"}}}}, "[?]")
	for _, s := range []string{"# Bigger *one*\n# To\n", "(d)).\n\n1\\. x\n", "- two  \n  hai\n", "> said she\n>\n> [?]\n", "| A<br>x\\|y |"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in\n%s", s, out)
		}
	}
}

func TestTXT(t *testing.T) {
	out, err := WriteText("One\r\n\r\n  Two\r\n", Translated, []Change{{Block: 1, Pieces: []Piece{{Text: "Hai\nba"}}}}, "")
	if err != nil || out != "One\r\n\r\n  Hai ba\r\n" {
		t.Fatalf("%q %v", out, err)
	}
	row := strings.Repeat("word ", 13)
	if d := Text(strings.Repeat(row+"\n", 4) + "end.\n\nNext"); len(d.Blocks) != 2 {
		t.Error(len(d.Blocks))
	}
}

func TestPlainText(t *testing.T) {
	cell := func(s string) string { return `<w:tc><w:p><w:r><w:t>` + s + `</w:t></w:r></w:p></w:tc>` }
	file := docx(t, `<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Báo giá</w:t></w:r></w:p><w:tbl><w:tr>`+cell("Cửa")+cell("5")+`</w:tr><w:tr>`+cell("Kính")+cell("")+`</w:tr></w:tbl>`, nil)
	got, err := worker("worker").Plain(t.Context(), DOCX, file)
	if err != nil || got != "# Báo giá\n| Cửa | 5 |\n| Kính |  |" {
		t.Errorf("%q %v", got, err)
	}
	if got, err := worker("worker").Plain(t.Context(), MD, []byte("| a | b |\n")); err != nil || got != "| a | b |\n" {
		t.Errorf("%q %v", got, err)
	}
}
