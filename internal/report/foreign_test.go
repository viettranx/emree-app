package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestEveryTemplateGoesThroughAFile(t *testing.T) {
	for _, x := range Templates() {
		b, err := Encode(x)
		if err != nil {
			t.Fatal(x.ID, err)
		}
		back, err := Decode(b)
		if err != nil {
			t.Fatal(x.ID, err)
		}
		if again, _ := Encode(back); !bytes.Equal(b, again) {
			t.Errorf("%s came back different", x.ID)
		}
	}
}

func TestAForeignTemplateIsRefusedAsAWhole(t *testing.T) {
	good, _ := Find("kinh-doanh")
	file, _ := Encode(good)
	with := func(f func(m map[string]any)) string {
		var m map[string]any
		_ = json.Unmarshal(file, &m)
		f(m)
		b, _ := json.Marshal(m)
		return string(b)
	}
	block := func(key string, v any) string {
		return with(func(m map[string]any) { m["blocks"].([]any)[0].(map[string]any)[key] = v })
	}
	bad := map[string]string{
		"nothing":            "",
		"no JSON":            "<html>",
		"a list":             "[]",
		"something behind":   string(file) + "{}",
		"an unknown key":     with(func(m map[string]any) { m["script"] = "x" }),
		"a key in a block":   block("html", "<b>"),
		"an unknown kind":    block("kind", "iframe"),
		"a colour with code": with(func(m map[string]any) { m["accent"] = "#fff;}</style>" }),
		"a long text":        with(func(m map[string]any) { m["name"] = strings.Repeat("a", 5000) }),
		"a control sign":     with(func(m map[string]any) { m["title"] = "a\x00b" }),
		"no table":           with(func(m map[string]any) { m["tables"] = []any{} }),
		"many blocks": with(func(m map[string]any) {
			l := m["blocks"].([]any)
			for len(l) <= mostSteps {
				l = append(l, l[0])
			}
			m["blocks"] = l
		}),
		"too large":     with(func(m map[string]any) { m["about"] = strings.Repeat("a", MaxTemplate) }),
		"no real UTF-8": strings.Replace(string(file), good.Name, "\xff\xfe", 1),
		"deep":          strings.Repeat(`{"a":`, 50_000) + "1" + strings.Repeat("}", 50_000),
	}
	for name, text := range bad {
		if _, err := Decode([]byte(text)); !errors.Is(err, ErrTemplate) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Decode([]byte(with(func(m map[string]any) { m["format"] = Format + 1; m["later"] = 1 }))); !errors.Is(err, ErrNewer) {
		t.Error("a newer file:", err)
	}
}

func TestWordsOfAForeignTemplateStayWords(t *testing.T) {
	x, _ := Find("kinh-doanh")
	const evil = `</title><script src="https://a.example/x.js"></script>`
	x.Title, x.Name, x.Blocks[0].Title, x.Blocks[1].Title = evil, evil, evil, evil
	raw, err := Encode(x)
	if err != nil {
		t.Fatal(err)
	}
	if x, err = Decode(raw); err != nil {
		t.Fatal(err)
	}
	e, _ := ExampleOf("kinh-doanh", "2026-12-24")
	in := Input{Tables: map[string]Source{}, Today: "2026-12-24"}
	for id, table := range e.Tables {
		for _, s := range x.Tables {
			if s.ID == id {
				in.Tables[id] = Source{Table: table, Roles: s.Assign(table, Choices{}).Roles}
			}
		}
	}
	var b bytes.Buffer
	if err := Render(&b, Build(x, in), Options{}); err != nil {
		t.Fatal(err)
	}
	if page := b.String(); strings.Contains(page, "<script") || !strings.Contains(page, "&lt;script") || strings.Contains(page, `src="`) {
		t.Error("a text became a part of the page")
	}
}
