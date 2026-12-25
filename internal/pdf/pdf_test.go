package pdf

import (
	"os"
	"strings"
	"testing"

	"localai/internal/parsers"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		run := parsers.RunWorker
		if os.Args[2] == "pdf" {
			run = RunChild
		}
		if err := run(os.Stdin, os.Stdout); err != nil {
			_, _ = os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestCleanTakesOutWhatRunsOrFetches(t *testing.T) {
	out, err := clean([]byte(`<!doctype html><html><head><base href="http://a.b/"><meta http-equiv="refresh" content="0;url=http://a.b"><link rel="stylesheet" href="http://a.b/x.css"><script>bad()</script></head>
		<body onload="bad()"><img src="http://a.b/p.png"><img src="data:image/png;base64,AA"><a href="javascript:bad()">x</a><a href="https://a.b">y</a><iframe src="file:///etc/passwd"></iframe><p>Chữ còn lại</p></body></html>`), false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, bad := range []string{"bad()", "http://a.b", "refresh", "iframe", "<base"} {
		if strings.Contains(s, bad) {
			t.Errorf("%q is still there:\n%s", bad, s)
		}
	}
	for _, good := range []string{"Chữ còn lại", "data:image/png", `href="https://a.b"`, "default-src 'none'"} {
		if !strings.Contains(s, good) {
			t.Errorf("%q is gone:\n%s", good, s)
		}
	}
}

func TestAPageWithAStyleKeepsItsLook(t *testing.T) {
	for page, own := range map[string]bool{"<style>td{color:red}</style><p>a": true, "<p>a": false} {
		out, err := clean([]byte(page), false)
		if err != nil || strings.Contains(string(out), "border-collapse") == own || !strings.Contains(string(out), "size:A4") {
			t.Errorf("%s: %s %v", page, out, err)
		}
	}
}

func TestMakesPDF(t *testing.T) {
	if !Ready() {
		t.Skip("no browser here")
	}
	w := &parsers.Worker{Program: os.Args[0], Args: []string{"worker", "parse"}, Limits: parsers.DefaultLimits}
	text := "# Biên bản họp\n\n**Quyết định:** chốt <b>giá</b> 1.250.000 đ\n\n- Lan gửi báo giá\n\n| Tên | Tiền |\n|---|---|\n| Nguyễn An | 12 |\n" + strings.Repeat("\nMột dòng dài để có trang thứ hai của tài liệu này.\n", 60)
	word, err := parsers.NewDOCX(text)
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{"a.md": []byte(text), "a.docx": word, "a.html": pageOf(text, false)} {
		out, err := Maker{w}.PDF(t.Context(), name, file)
		if err != nil {
			t.Fatal(name, err)
		}
		if keep := os.Getenv("KEEP_PDF"); keep != "" {
			_ = os.WriteFile(keep+"/"+name+".pdf", out, 0o600)
		}
		back, err := w.Plain(t.Context(), parsers.PDF, out)
		if err != nil {
			t.Fatal(name, err)
		}
		for _, want := range []string{"[Trang 2/", "Biên bản họp", "chốt <b>giá</b> 1.250.000 đ", "| Nguyễn An | 12 |"} {
			if !strings.Contains(back, want) {
				t.Errorf("%s: %q is missing in\n%.900s", name, want, back)
			}
		}
	}
}
