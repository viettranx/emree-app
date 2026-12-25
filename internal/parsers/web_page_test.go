package parsers

import (
	"slices"
	"strings"
	"testing"
)

func TestAPageOfTheInternet(t *testing.T) {
	long := strings.Repeat("Bộ nhớ 12 GB. ", 40)
	const around = `<title>RTX 5070</title><header>Đăng nhập</header><nav><a href="/gia">Bảng giá</a></nav>`
	for name, body := range map[string]string{
		"main":    `<main><header><h1>Card</h1><ul><li>Tiếng Đức</li></ul></header><p>` + long + `<a href="../b?x=1#c">trang sau</a></p></main><div>quảng cáo</div>`,
		"no main": `<article><header><h1>Card</h1></header><p>ngắn <a href="//example.org/b">trang sau</a></p></article><aside>quảng cáo</aside>`,
	} {
		got, err := readWebPage([]byte(around+body+`<footer>Liên hệ</footer>`), "https://example.com/a/b/", DefaultLimits)
		if err != nil || got.Title != "RTX 5070" || got.Cut {
			t.Fatal(name, got, err)
		}
		if !strings.HasPrefix(got.Text, "# Card") || !strings.Contains(got.Text, "trang sau") || strings.Contains(got.Text, "http") {
			t.Errorf("%s: %s", name, got.Text)
		}
		for _, bad := range []string{"Đăng nhập", "quảng cáo", "Liên hệ", "Bảng giá", "Tiếng Đức"} {
			if strings.Contains(got.Text, bad) {
				t.Errorf("%s: %q is left", name, bad)
			}
		}
		next := map[string]string{"main": "https://example.com/a/b?x=1", "no main": "https://example.org/b"}[name]
		if !slices.Contains(got.Links, Link{"Bảng giá", "https://example.com/gia"}) || !slices.Contains(got.Links, Link{"trang sau", next}) {
			t.Errorf("%s: %+v", name, got.Links)
		}
	}
}
