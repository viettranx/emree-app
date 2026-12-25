package report

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func editing(t *testing.T, id string) (*Book, Template, Input) {
	t.Helper()
	x, _ := Find(id)
	in := exampleInput(t, x)
	x, in.Tables = x.For(in.Tables)
	x = x.Editable()
	return Read(x, in.Tables, in.Today), x, in
}

func step(t *testing.T, x Template, id string) Step {
	t.Helper()
	i := slices.IndexFunc(x.Blocks, func(s Step) bool { return s.ID == id })
	if i < 0 {
		t.Fatal("no block", id)
	}
	return x.Blocks[i]
}

func TestEveryOfferedChangeWorks(t *testing.T) {
	for _, x := range Templates() {
		if x.ID == "bien-ban-hop" {
			continue
		}
		book, x, in := editing(t, x.ID)
		if len(book.Metrics(x)) == 0 || len(book.Groups(x, "")) == 0 {
			t.Errorf("%s: nothing to choose", x.ID)
		}
		try := func(c Change) {
			t.Helper()
			y, err := book.With(x, c)
			if err != nil {
				t.Errorf("%s: %+v on %q: %v", x.ID, c, step(t, x, c.Block).Title, err)
				return
			}
			if !book.Holds(y) {
				return
			}
			s := step(t, y, c.Block)
			y.Blocks = []Step{s}
			if r := book.Build(y, in); len(r.Blocks) != 1 || r.Blocks[0].Title == "" || strings.Contains(r.Blocks[0].Title, "{") {
				t.Errorf("%s: nothing left after %+v: %+v", x.ID, c, s)
			}
		}
		for _, o := range book.Outline(x) {
			if o.Missing != "" {
				t.Errorf("%s: %q lacks %s", x.ID, o.Title, o.Missing)
			}
			for _, form := range o.Forms {
				try(Change{Op: "form", Block: o.ID, Value: form})
			}
			if o.Grain != "" {
				for _, g := range Grains() {
					try(Change{Op: "grain", Block: o.ID, Value: g})
				}
			}
			if o.Metric != "" && !strings.HasPrefix(o.Metric, "own:") && step(t, x, o.ID).Table == "" {
				if !slices.ContainsFunc(book.Metrics(x), func(c Choosable) bool { return c.ID == o.Metric }) {
					t.Errorf("%s: %s is not among the numbers", x.ID, o.Metric)
				}
			}
			if o.Top > 0 {
				try(Change{Op: "top", Block: o.ID, Value: "5"})
			}
		}
	}
}

func TestChangesAreChecked(t *testing.T) {
	book, x, in := editing(t, "kinh-doanh")
	chart := x.Blocks[slices.IndexFunc(x.Blocks, func(s Step) bool { return s.Form == "stack" })].ID
	for _, c := range []Change{{Op: "form", Block: chart, Value: "gauge"}, {Op: "metric", Block: chart, Value: "sales.secret"}, {Op: "by", Block: chart, Value: "@Cột lạ"}, {Op: "top", Block: x.Blocks[0].ID, Value: "5"},
		{Op: "accent", Value: "red;}"}, {Op: "switch", Value: "note"}, {Op: "period", Value: "custom"}, {Op: "explode", Block: chart}, {Op: "hide", Block: "nothing"}, {Op: "form", Block: x.Blocks[0].ID, Value: "donut"}} {
		_, err := book.With(x, c)
		if no := (*Refused)(nil); !errors.As(err, &no) || no.Text == "" {
			t.Errorf("%+v: %v", c, err)
		}
	}
	months, err := book.With(x, Change{Op: "grain", Block: chart, Value: "month"})
	if err != nil || step(t, x, chart).Grain == "month" {
		t.Fatal("the first template changed", err)
	}
	months, err = book.With(months, Change{Op: "form", Block: chart, Value: "column"})
	if s := step(t, months, chart); err != nil || s.Grain != "month" || s.Form != "column" {
		t.Errorf("%+v %v", s, err)
	}
	moved, _ := book.With(x, Change{Op: "move", Block: x.Blocks[0].ID, To: 2})
	if moved.Blocks[2].ID != x.Blocks[0].ID || len(moved.Blocks) != len(x.Blocks) {
		t.Error("moved to another place")
	}
	more, err := book.With(x, Change{Op: "add", Block: x.Blocks[1].ID})
	if err != nil || len(more.Blocks) != len(x.Blocks)+1 || more.Blocks[2].Metric == "" {
		t.Error("add", err)
	}
	more.Blocks = more.Blocks[2:3]
	if r := book.Build(more, in); len(r.Blocks) != 1 {
		t.Error("the new block is empty")
	}
	rate, err := book.With(x, Change{Op: "metric", Block: chart, Value: "sales.margin"})
	if s := step(t, rate, chart); err != nil || s.Form == "stack" || s.Split != nil {
		t.Errorf("a rate is stacked: %+v %v", s, err)
	}
}

func TestATemplateOfAStranger(t *testing.T) {
	x, _ := Find("kinh-doanh")
	good, err := Encode(x.Editable())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(good); err != nil {
		t.Fatal(err)
	}
	change := func(f func(m map[string]any)) string {
		var m map[string]any
		_ = json.Unmarshal(good, &m)
		f(m)
		b, _ := json.Marshal(m)
		return string(b)
	}
	first := func(m map[string]any) map[string]any { return m["blocks"].([]any)[2].(map[string]any) }
	for name, raw := range map[string]string{
		"nothing":         "",
		"a list":          "[]",
		"behind it":       string(good) + "{}",
		"unknown key":     change(func(m map[string]any) { m["script"] = "x" }),
		"unknown key in":  change(func(m map[string]any) { first(m)["html"] = "<b>" }),
		"unknown metric":  change(func(m map[string]any) { first(m)["metric"] = "sales.x" }),
		"unknown role":    change(func(m map[string]any) { first(m)["by"] = "secret" }),
		"unknown form":    change(func(m map[string]any) { first(m)["form"] = "map" }),
		"colour":          change(func(m map[string]any) { m["accent"] = "url(x)" }),
		"many blocks":     change(func(m map[string]any) { b := m["blocks"].([]any); m["blocks"] = slices.Concat(b, b, b, b) }),
		"long text":       change(func(m map[string]any) { m["name"] = strings.Repeat("a", 5000) }),
		"same id":         change(func(m map[string]any) { first(m)["id"] = "b1" }),
		"id with a quote": change(func(m map[string]any) { first(m)["id"] = `b"><script>` }),
		"large":           strings.Repeat(" ", MaxTemplate) + string(good),
	} {
		if _, err := Decode([]byte(raw)); !errors.Is(err, ErrTemplate) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Decode([]byte(change(func(m map[string]any) { m["format"] = 2 }))); !errors.Is(err, ErrNewer) {
		t.Error("newer", err)
	}
}
