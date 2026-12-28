package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

const plan = `<h2>V. PHÂN CÔNG</h2><p>Dự kiến <b>đậm</b>, <i>nghiêng</i> &amp; <code>a&lt;b</code></p>
<ul><li>Thi văn nghệ<ul><li><b>Hình thức:</b> hát</li></ul></li><li>Trò chơi</li></ul>
<ol start="3"><li><p>Ba</p><p>thêm</p></li><li>Bốn</li></ol><blockquote><p>Lời nhắn</p></blockquote><pre><code>x = 1
y = 2</code></pre><hr>
<table><thead><tr><th>Bộ phận</th><th align="right">Chi phí</th></tr></thead><tbody><tr><td>Hậu cần<br>(Logistics)</td><td align="right">1,5</td></tr><tr><td>=1+1</td></tr></tbody></table>
<p>Hết</p><table><tr><td>-5</td></tr></table>`

func parts(t *testing.T, file []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(b)
		for d := xml.NewDecoder(bytes.NewReader(b)); ; {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatal(f.Name, err)
			}
		}
	}
	return out
}

func TestAWordFileKeepsTheForm(t *testing.T) {
	file, err := Word(plan)
	if err != nil {
		t.Fatal(err)
	}
	if to := os.Getenv("WORD_SAMPLE"); to != "" {
		_ = os.WriteFile(to, file, 0o600)
	}
	all := parts(t, file)
	document := all["word/document.xml"]
	for _, want := range []string{
		`<w:pStyle w:val="Heading2"/>`,
		`<w:rPr><w:b/></w:rPr><w:t xml:space="preserve">đậm`,
		`a&lt;b`,
		`<w:ilvl w:val="1"/><w:numId w:val="1"/>`, // the list inside the list
		`<w:ilvl w:val="0"/><w:numId w:val="2"/>`,
		`<w:tblHeader/>`,
		`<w:jc w:val="right"/>`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("missing %s", want)
		}
	}
	if n := strings.Count(document, `<w:numId w:val="2"/>`); n != 2 {
		t.Errorf("%d numbers for two items", n)
	}
	if strings.Count(document, "<w:tc>") != 7 {
		t.Error("a short row was not filled")
	}
	if !strings.Contains(all["word/numbering.xml"], `<w:startOverride w:val="3"/>`) {
		t.Error("the list does not start at 3")
	}
}

func TestTheTablesOfAnAnswer(t *testing.T) {
	got, err := CSV(plan)
	want := "\uFEFFBộ phận,Chi phí\n\"Hậu cần\n(Logistics)\",\"1,5\"\n'=1+1\n\n-5\n"
	if err != nil || string(got) != want {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := CSV("<p>Không có bảng</p>"); err == nil {
		t.Fatal("a file without a table")
	}
}

func TestADeepPageDoesNoHarm(t *testing.T) {
	if _, err := Word(strings.Repeat("<ul><li>x", 200)); err != nil {
		t.Fatal(err)
	}
}
