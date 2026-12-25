package report

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"strings"
	"testing"
)

func TestThePolicyNamesTheStyleABrowserSees(t *testing.T) {
	old := css
	defer func() { css = old }()
	css = strings.ReplaceAll(strings.ReplaceAll(css, "\r\n", "\n"), "\n", "\r\n") // as in a checkout on Windows
	var b strings.Builder
	if err := Render(&b, Report{Head: Head{Title: "x"}}, Options{}); err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(b.String(), "<style>")
	style, _, ok := strings.Cut(rest, "</style>")
	sum := sha256.Sum256([]byte(strings.ReplaceAll(style, "\r\n", "\n")))
	if !ok || !strings.Contains(html.UnescapeString(b.String()), base64.StdEncoding.EncodeToString(sum[:])) {
		t.Error("a browser would refuse the style")
	}
}
