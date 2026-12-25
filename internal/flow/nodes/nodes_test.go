package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"localai/internal/flow"
	"localai/internal/parsers"
	"localai/internal/storage"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "worker" { // the test program plays the worker
		if parsers.RunWorker(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func registry(t *testing.T, more ...flow.Definition) *flow.Registry {
	t.Helper()
	fake := flow.Definition{Manifest: flow.Manifest{Type: "fake.table", Version: 1, Title: "x", Outputs: []flow.Output{{ID: "b", Title: "Bảng", Kind: flow.Table}}}, Run: func(context.Context, *flow.Call) (map[string]flow.Value, error) {
		v, _ := flow.NewValue(flow.Table, json.RawMessage(`{"columns":["n","k"],"rows":[[1,"a"],[2,"b"],[3,"c"]]}`))
		return out("b", v), nil
	}}
	w := &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
	r, err := flow.NewRegistry(slices.Concat(Basic(), WithFiles(w), Tables(), more, []flow.Definition{fake})...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type bench struct {
	*flow.Engine
	t *testing.T
}

func start(t *testing.T, more ...flow.Definition) bench {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	e, err := flow.Open(t.Context(), flow.Options{Store: s, Nodes: registry(t, more...)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return bench{e, t}
}

func graph(t *testing.T, nodes string, wires ...string) *flow.Workflow {
	t.Helper()
	b, _ := json.Marshal(append([]string{}, wires...))
	w, err := flow.Decode([]byte(`{"format":1,"id":"x","rev":1,"name":"Thử","nodes":[` + nodes + `],"edges":` + string(b) + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (b bench) begin(form, nodes string, wires ...string) string {
	b.t.Helper()
	w, err := b.Create(b.t.Context(), graph(b.t, nodes, wires...), flow.Mine)
	if err != nil {
		b.t.Fatal(err)
	}
	var o flow.StartOptions
	if form != "" {
		if err := json.Unmarshal([]byte(form), &o.Form); err != nil {
			b.t.Fatal(err)
		}
	}
	run, problems, err := b.Start(b.t.Context(), w.ID, o)
	if err != nil {
		b.t.Fatal(err, problems)
	}
	return run
}

func (b bench) until(run string, state string) flow.RunView {
	b.t.Helper()
	v := b.ends(run, state)
	if state == "done" && v.Code != "" {
		b.t.Fatalf("%s %+v", v.Code, v.Errors)
	}
	return v
}

func (b bench) ends(run string, state string) flow.RunView {
	b.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		v, err := b.View(context.Background(), run)
		if err != nil {
			b.t.Fatal(err)
		}
		if v.State == state {
			return v
		}
		if v.State == "failed" || v.State == "done" {
			b.t.Fatalf("%s %s %+v", v.State, v.Code, v.Errors)
		}
	}
	b.t.Fatal("the run does not get to " + state)
	return flow.RunView{}
}

func say(v flow.Value) string {
	if v.Gap != "" {
		return "-"
	}
	if !v.List {
		return v.Text()
	}
	var l []string
	for _, i := range v.Items {
		l = append(l, say(i))
	}
	return "[" + strings.Join(l, "|") + "]"
}

func (b bench) shows(run, node string) string {
	b.t.Helper()
	out, err := b.Outputs(b.t.Context(), run, node)
	if err != nil {
		var f *flow.Failure
		if errors.As(err, &f) {
			return f.Code
		}
		b.t.Fatal(err)
	}
	return say(out[flow.ResultPort])
}

const showZ = `{"id":"z","type":"out.show@1"}`

func TestNodesInAWorkflow(t *testing.T) {
	for _, c := range []struct {
		name, form, nodes string
		wires             []string
		want              string
	}{
		{"text from the form", `{"a":"chào"}`, `{"id":"a","type":"in.text@1"},` + showZ, []string{"a.t>z.v"}, "chào"},
		{"text left empty", ``, `{"id":"a","type":"in.text@1","params":{"required":false}},` + showZ, []string{"a.t>z.v"}, ""},
		{"number that is ready", ``, `{"id":"a","type":"in.number@1","params":{"default":2.5}},` + showZ, []string{"a.n>z.v"}, "2.5"},
		{"switch", `{"a":false}`, `{"id":"a","type":"in.bool@1"},` + showZ, []string{"a.b>z.v"}, "false"},
		{"first choice", ``, `{"id":"a","type":"in.choice@1","params":{"options":["x","y"]}},` + showZ, []string{"a.t>z.v"}, "x"},
		{"several choices", `{"a":["y","x"]}`, `{"id":"a","type":"in.choice@1","params":{"options":["x","y","z"],"multiple":true}},` + showZ, []string{"a.t>z.v"}, "[x|y]"},
		{"fixed value", ``, `{"id":"a","type":"flow.value@1","params":{"kind":"number","value":7}},` + showZ, []string{"a.o>z.v"}, "7"},
		{"fixed value in the form", `{"a":"mới"}`, `{"id":"a","type":"flow.value@1","params":{"value":"cũ","in_form":true}},` + showZ, []string{"a.o>z.v"}, "mới"},
		{"join with titles", ``, `{"id":"a","type":"flow.value@1","title":"Một","params":{"value":"1"}},{"id":"b","type":"flow.value@1","title":"Hai","params":{"value":"2"}},{"id":"j","type":"text.join@1","params":{"titles":true,"separator":"line"}},` + showZ,
			[]string{"a.o>j.t_2", "b.o>j.t_1", "j.o>z.v"}, "## Hai\n\n2\n## Một\n\n1"},
		{"join by a sign of one's own", `{"a":["x","y"]}`, `{"id":"a","type":"in.choice@1","params":{"options":["x","y"],"multiple":true}},{"id":"j","type":"text.join@1","params":{"separator":"custom","custom":" / "}},` + showZ, []string{"a.t>j.t_1", "j.o>z.v"}, "x / y"},
		{"a list without its empty things", ``, `{"id":"a","type":"in.text@1","params":{"required":false}},{"id":"b","type":"flow.value@1","params":{"value":"b"}},{"id":"l","type":"flow.list@1"},` + showZ, []string{"a.t>l.a_1", "b.o>l.a_2", "l.o>z.v"}, "[b]"},
		{"the last thing", `{"a":["x","y"]}`, `{"id":"a","type":"in.choice@1","params":{"options":["x","y"],"multiple":true}},{"id":"i","type":"flow.item@1","params":{"which":"last"}},` + showZ, []string{"a.t>i.a", "i.o>z.v"}, "y"},
		{"the number comes from a node", `{"a":["x","y"],"n":2}`, `{"id":"a","type":"in.choice@1","params":{"options":["x","y"],"multiple":true}},{"id":"n","type":"in.number@1"},{"id":"i","type":"flow.item@1","params":{"which":"nth"}},` + showZ, []string{"a.t>i.a", "n.n>i.n", "i.o>z.v"}, "y"},
		{"template with variables for each thing", `{"a":["an","bình"],"n":1234567.5}`, `{"id":"a","type":"in.choice@1","params":{"options":["an","bình"],"multiple":true}},{"id":"n","type":"in.number@1"},
			{"id":"m","type":"text.template@1","params":{"template":[{"auto":"index"},{"text":". Chào "},{"var":"v_ten","format":"upper"},{"text":", "},{"var":"v_n","format":"number"}]}},` + showZ,
			[]string{"a.t>m.v_ten", "n.n>m.v_n", "m.t>z.v"}, "[1. Chào AN, 1.234.567,5|2. Chào BÌNH, 1.234.567,5]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := start(t)
			run := b.begin(c.form, c.nodes, c.wires...)
			if b.until(run, "done"); b.shows(run, "z") != c.want {
				t.Errorf("got %q, want %q", b.shows(run, "z"), c.want)
			}
		})
	}
}

func TestIf(t *testing.T) {
	record := `{"total":"25000000","seller":"Cty ACE","none":""}`
	for _, c := range []struct {
		name, when, missing, want string
	}{
		{"larger", `[{"field":"total","op":"gt","value":20000000}]`, "no", "y"},
		{"and", `[{"field":"total","op":"gt","value":20000000},{"field":"seller","op":"contains","value":"xyz"}]`, "no", "n"},
		{"or", `[{"field":"total","op":"lt","value":1},{"field":"seller","op":"contains","value":"ace","or":true}]`, "no", "y"},
		{"and before or", `[{"field":"seller","op":"contains","value":"ace"},{"field":"total","op":"gt","value":1,"or":true},{"field":"total","op":"lt","value":0}]`, "no", "y"},
		{"empty", `[{"field":"none","op":"empty"}]`, "no", "y"},
		{"equal numbers", `[{"field":"total","op":"eq","value":25000000}]`, "no", "y"},
		{"missing goes the other way", `[{"field":"gone","op":"ne","value":"x"}]`, "no", "n"},
		{"what is there is enough", `[{"field":"gone","op":"eq","value":true},{"field":"seller","op":"contains","value":"ace","or":true},{"field":"gone","op":"eq","value":true,"or":true}]`, "error", "y"},
		{"one that is wrong is enough", `[{"field":"gone","op":"eq","value":1},{"field":"seller","op":"eq","value":"x"}]`, "error", "n"},
		{"nothing settles it", `[{"field":"seller","op":"eq","value":"x"},{"field":"gone","op":"eq","value":1,"or":true}]`, "error", "data_missing"},
		{"missing is an error", `[{"field":"gone","op":"ne","value":"x"}]`, "error", "data_missing"},
	} {
		v, _ := flow.NewValue(flow.JSON, json.RawMessage(record))
		d := flowIf()
		raw, _ := json.Marshal(c.missing)
		got, err := d.Run(t.Context(), &flow.Call{Settings: flow.Settings{"when": json.RawMessage(c.when), "missing": raw}, In: map[string]flow.Value{"v": v}})
		way := ""
		for id := range got {
			way = id
		}
		if f := (*flow.Failure)(nil); errors.As(err, &f) {
			way = f.Code
		}
		if way != c.want {
			t.Errorf("%s: %s", c.name, way)
		}
	}
}

func TestTemplateWithData(t *testing.T) {
	data, _ := flow.NewValue(flow.JSON, json.RawMessage(`{"name":"Họp tuần","day":"2026-12-23","tasks":["gửi thư","gọi khách"],"rows":[{"a":1,"b":"x|y"},{"a":2}],"none":[]}`))
	for _, c := range []struct{ name, template, lists, empty, want string }{
		{"fields", `[{"text":"# "},{"field":"name"},{"text":"\nNgày "},{"field":"day","format":"date"}]`, "bullets", "drop", "# Họp tuần\nNgày 23/12/2026"},
		{"numbered list", `[{"field":"tasks"}]`, "numbers", "drop", "1. gửi thư\n2. gọi khách"},
		{"table", `[{"field":"rows"}]`, "table", "drop", "| a | b |\n| --- | --- |\n| 1 | x\\|y |\n| 2 |  |"},
		{"an empty part goes with its heading", `[{"text":"Mở đầu\n\n## Việc\n\n"},{"field":"none"},{"text":"\n\n## Hết\n\nXong"}]`, "bullets", "drop", "Mở đầu\n\n## Hết\n\nXong"},
		{"heading and variable in one paragraph", `[{"text":"A\n\n## Việc\n"},{"field":"gone"}]`, "bullets", "drop", "A"},
		{"or is named", `[{"text":"Việc: "},{"field":"gone"}]`, "bullets", "unknown", "Việc: Chưa rõ"},
		{"or gets its own words", `[{"text":"Việc: "},{"field":"gone","empty":"không có"}]`, "bullets", "drop", "Việc: không có"},
	} {
		lists, _ := json.Marshal(c.lists)
		none, _ := json.Marshal(c.empty)
		d := textTemplate()
		got, err := d.Run(t.Context(), &flow.Call{Settings: flow.Settings{"template": json.RawMessage(c.template), "lists": lists, "empty": none}, In: map[string]flow.Value{"d": data}})
		if err != nil || got["t"].Text() != c.want {
			t.Errorf("%s: %q %v", c.name, got["t"].Text(), err)
		}
	}
}

func TestCheckAsksThePerson(t *testing.T) {
	b := start(t)
	nodes := `{"id":"a","type":"in.text@1"},{"id":"q","type":"flow.check@1","params":{"only_if":[{"op":"contains","value":"?"}],"fields":[{"id":"paid","title":"Đã trả tiền","kind":"bool","required":true}]}},
		{"id":"m","type":"text.template@1","params":{"template":[{"var":"v_1"},{"text":" "},{"field":"paid"}]}},` + showZ
	wires := []string{"a.t>q.v", "q.o>m.v_1", "q.a>m.d", "m.t>z.v"}
	run := b.begin(`{"a":"chắc chắn"}`, nodes, wires...)
	if b.until(run, "done"); b.shows(run, "z") != "chắc chắn " {
		t.Errorf("%q", b.shows(run, "z"))
	}
	run = b.begin(`{"a":"thật à?"}`, nodes, wires...)
	b.until(run, "waiting_confirm")
	if err := b.Answer(t.Context(), run, "q", 0, flow.Reply{OK: true, Fields: map[string]json.RawMessage{"paid": json.RawMessage(`true`)}}); err != nil {
		t.Fatal(err)
	}
	if b.until(run, "done"); b.shows(run, "z") != "thật à? Có" {
		t.Errorf("%q", b.shows(run, "z"))
	}
}

func TestNodeProblems(t *testing.T) {
	r := registry(t)
	for want, c := range map[string]struct {
		nodes string
		wires []string
	}{
		"setting_missing a.options":  {`{"id":"a","type":"in.choice@1"}`, nil},
		"setting_invalid a.options":  {`{"id":"a","type":"in.choice@1","params":{"options":["x","x"]}}`, nil},
		"setting_invalid a.max":      {`{"id":"a","type":"in.number@1","params":{"min":3,"max":2}}`, nil},
		"setting_invalid a.default":  {`{"id":"a","type":"in.number@1","params":{"default":9,"max":2}}`, nil},
		"setting_invalid a.value":    {`{"id":"a","type":"flow.value@1","params":{"kind":"number","value":"x"}}`, nil},
		"setting_missing a.when":     {`{"id":"v","type":"in.text@1"},{"id":"a","type":"flow.if@1"}`, []string{"v.t>a.v"}},
		"setting_invalid a.when":     {`{"id":"v","type":"in.text@1"},{"id":"a","type":"flow.if@1","params":{"when":[{"op":"like","value":1}]}}`, []string{"v.t>a.v"}},
		"input_missing a.d":          {`{"id":"a","type":"text.template@1","params":{"template":[{"field":"x"}]}}`, nil},
		"setting_missing a.template": {`{"id":"a","type":"text.template@1"}`, nil},
		"input_missing a.v":          {`{"id":"a","type":"out.show@1"}`, nil},
	} {
		_, problems := r.Check(graph(t, c.nodes, c.wires...))
		if len(problems) != 1 || problems[0].Code+" "+problems[0].Node+"."+problems[0].Port != want {
			t.Errorf("%s: %+v", want, problems)
		}
	}
}

func TestFormMistakes(t *testing.T) {
	b := start(t)
	for form, c := range map[string]struct{ node, code string }{
		`{}`:                 {`{"id":"a","type":"in.text@1"}`, "form_missing"},
		`{"a":"dài quá"}`:    {`{"id":"a","type":"in.text@1","params":{"max":3}}`, "form_invalid"},
		`{"a":101}`:          {`{"id":"a","type":"in.number@1","params":{"max":100}}`, "form_invalid"},
		`{"a":"1"}`:          {`{"id":"a","type":"in.number@1"}`, "form_invalid"},
		`{"a":"yes"}`:        {`{"id":"a","type":"in.bool@1"}`, "form_invalid"},
		`{"a":"khác"}`:       {`{"id":"a","type":"in.choice@1","params":{"options":["x"]}}`, "form_invalid"},
		`{"a":["x","khác"]}`: {`{"id":"a","type":"in.choice@1","params":{"options":["x"],"multiple":true}}`, "form_invalid"},
	} {
		w, err := b.Create(t.Context(), graph(t, c.node), flow.Mine)
		if err != nil {
			t.Fatal(err)
		}
		var o flow.StartOptions
		_ = json.Unmarshal([]byte(form), &o.Form)
		if _, problems, err := b.Start(t.Context(), w.ID, o); !errors.Is(err, flow.ErrProblems) || len(problems) != 1 || problems[0].Code != c.code {
			t.Errorf("%s: %+v %v", form, problems, err)
		}
	}
}

func TestManifestsAreJSON(t *testing.T) {
	b, err := json.Marshal(registry(t).Manifests())
	if err != nil || !strings.Contains(string(b), `"type":"flow.if"`) {
		t.Fatal(err)
	}
}
