package flow

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	tA    = `{"id":"a","type":"text@1"}`
	wordL = `{"id":"l","type":"words@1"}`
	workB = `{"id":"b","type":"work@1"}`
	showZ = `{"id":"z","type":"show@1"}`
)

func TestCheckFindsProblems(t *testing.T) {
	r := (&bench{ran: map[string]int{}}).nodes(t)
	for _, c := range []struct {
		name  string
		nodes string
		wires []string
		want  string // code node.port
	}{
		{"nothing", ``, nil, "empty ."},
		{"bad id", `{"id":"a.b","type":"text@1"}`, nil, "node_id_invalid ."},
		{"same id", tA + "," + tA, nil, "node_duplicate a."},
		{"unknown type", `{"id":"a","type":"magic@1"}`, nil, "type_unknown a."},
		{"type without version", `{"id":"a","type":"text"}`, nil, "type_unknown a."},
		{"newer type", `{"id":"a","type":"text@2"}`, nil, "type_newer a."},
		{"wire from nowhere", tA + "," + workB, []string{"a.t>b.t", "q.t>b.o"}, "wire_node b.o"},
		{"wire to nowhere", tA, []string{"a.t>q.t"}, "wire_node a.t"},
		{"no such output", tA + "," + workB, []string{"a.q>b.o", "a.t>b.t"}, "wire_port a.q"},
		{"no such input", tA + "," + workB, []string{"a.t>b.q", "a.t>b.t"}, "wire_port b.q"},
		{"setting that takes no wire", tA + "," + workB, []string{"a.t>b.must", "a.t>b.t"}, "wire_port b.must"},
		{"result has no outgoing wire", tA + "," + showZ + "," + workB, []string{"a.t>z.v", "z.result>b.t"}, "wire_port z.result|input_missing b.t"},
		{"error port without its policy", tA + "," + workB + "," + showZ, []string{"a.t>b.t", "b.error>z.v"}, "wire_port b.error|input_missing z.v"},
		{"repeated port without a number", tA + `,{"id":"j","type":"join@1"}`, []string{"a.t>j.t"}, "wire_port j.t|input_missing j.t"},
		{"same wire", tA + "," + workB, []string{"a.t>b.t", "a.t>b.t"}, "wire_duplicate b.t"},
		{"two wires", tA + `,{"id":"c","type":"text@1"},` + workB, []string{"a.t>b.t", "c.t>b.t"}, "port_taken b.t"},
		{"wrong kind", `{"id":"n","type":"number@1"},` + workB, []string{"n.n>b.t"}, "kind_mismatch b.t"},
		{"wrong kind for a setting", tA + "," + workB, []string{"a.t>b.t", "a.t>b.n"}, "kind_mismatch b.n"},
		{"lists of lists", wordL + `,{"id":"m","type":"words@1"},` + workB, []string{"l.l>m.v", "m.l>b.t"}, "list_too_deep b.t"},
		{"three lists deep", wordL + `,{"id":"m","type":"words@1"},{"id":"k","type":"words@1"}`, []string{"l.l>m.v", "m.l>k.v"}, "list_too_deep k.v"},
		{"missing input", workB, nil, "input_missing b.t"},
		{"loop", workB + `,{"id":"c","type":"work@1"},` + showZ, []string{"b.t>c.t", "c.t>b.t", "c.t>z.v"}, "cycle b.t|cycle c.t"},
		{"own loop", workB, []string{"b.t>b.t"}, "cycle b.t"},
		{"bad setting", tA + `,{"id":"b","type":"work@1","params":{"n":0}}`, []string{"a.t>b.t"}, "setting_invalid b.n"},
		{"missing setting", `{"id":"p","type":"prompt@1"}`, nil, "setting_missing p.p"},
		{"unknown setting is a warning", `{"id":"a","type":"text@1","params":{"old":1}}`, nil, "~setting_unknown a.old"},
		{"bad policy", `{"id":"a","type":"text@1","run":{"retry":9}}`, nil, "policy_invalid a."},
		{"fallback of the wrong kind", `{"id":"a","type":"text@1","run":{"on_error":"value","value":{"t":5}}}`, nil, "policy_invalid a."},
		{"bad switch", `{"id":"a","type":"text@1","disabled":"yes"}`, nil, "policy_invalid a."},
		{"one mistake is told once", `{"id":"n","type":"magic@1"},` + workB + `,{"id":"c","type":"work@1"}`, []string{"n.x>b.t", "b.t>c.t"}, "type_unknown n."},
		{"wired setting is not missing", tA + `,{"id":"p","type":"prompt@1"}`, []string{"a.t>p.p"}, ""},
		{"variable is a port", tA + `,{"id":"p","type":"prompt@1","params":{"p":[{"var":"v_1"}]}}`, []string{"a.t>p.v_1"}, ""},
		{"list into a single port", wordL + "," + workB + "," + showZ, []string{"l.l>b.t", "b.t>z.v"}, ""},
		{"single things into a list", tA + "," + wordL + `,{"id":"j","type":"join@1"}`, []string{"a.t>j.t_2", "l.l>j.t_1"}, ""},
		{"a node that is off needs nothing", `{"id":"b","type":"work@1","disabled":"off"}`, nil, ""},
	} {
		plan, problems := r.Check(graph(t, c.nodes, c.wires...))
		var got []string
		for _, p := range problems {
			s := p.Code + " " + p.Node + "." + p.Port
			if p.Warning {
				s = "~" + s
			}
			got = append(got, s)
			if p.Message == "" || strings.Contains(p.Message, "{") {
				t.Errorf("%s: message %q", c.name, p.Message)
			}
		}
		if s := strings.Join(got, "|"); s != c.want || (plan == nil) != Blocked(problems) {
			t.Errorf("%s: got %q, want %q", c.name, s, c.want)
		}
	}
}

func TestMixedKindsInOneList(t *testing.T) {
	any1 := Definition{Manifest: Manifest{Type: "any", Version: 1, Title: "x", Inputs: []Port{{ID: "a", Title: "Mục", Kinds: []Kind{Any}, Repeat: 2}}}, Run: (&Definition{}).Run}
	any1.Run = (&bench{ran: map[string]int{}}).nodes(t).byType["show"].Run
	r, err := NewRegistry(append([]Definition{any1}, *(&bench{ran: map[string]int{}}).nodes(t).byType["text"], *(&bench{ran: map[string]int{}}).nodes(t).byType["number"])...)
	if err != nil {
		t.Fatal(err)
	}
	_, problems := r.Check(graph(t, tA+`,{"id":"n","type":"number@1"},{"id":"g","type":"any@1"}`, "a.t>g.a_1", "n.n>g.a_2"))
	if len(problems) != 1 || problems[0].Code != "kinds_mixed" || problems[0].Port != "a_2" {
		t.Fatalf("%+v", problems)
	}
}

func TestFileKeepsWhatItDoesNotKnow(t *testing.T) {
	src := `{"format":1,"id":"x","rev":2,"name":"n","nodes":[{"id":"a","type":"future.box@7","params":{"deep":{"b":[1,2.50],"a":null},"big":12345678901234567890},"pos":[1,2],"look":{"c":3}}],"edges":["a.x>b.y"],"triggers":[{"type":"schedule"}],"subgraphs":{"s":{}}}`
	w, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"triggers":[{"type":"schedule"}]`, `"subgraphs":{"s":{}}`, `"look":{"c":3}`, `"deep":{"b":[1,2.50],"a":null}`, `12345678901234567890`, `"future.box@7"`, `"a.x>b.y"`} {
		if !strings.Contains(string(b), part) {
			t.Errorf("%s is lost in %s", part, b)
		}
	}
	again, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := Encode(again); err != nil || string(c) != string(b) {
		t.Error("a second round changes the file", err)
	}
}

func TestDecodeRefuses(t *testing.T) {
	many, _ := json.Marshal(make([]Node, maxNodes+1))
	for name, c := range map[string]struct {
		src  string
		want error
	}{
		"not JSON":       {`hello`, ErrFormat},
		"something else": {`{"nodes":[]}`, ErrFormat},
		"newer":          {`{"format":2,"nodes":{"other":"shape"}}`, ErrNewer},
		"bad wire":       {`{"format":1,"edges":["a>b"]}`, ErrFormat},
		"wrong shape":    {`{"format":1,"nodes":7}`, ErrFormat},
		"too many nodes": {`{"format":1,"nodes":` + string(many) + `}`, ErrTooBig},
		"too big":        {strings.Repeat(" ", MaxGraph+1), ErrTooBig},
	} {
		if _, err := Decode([]byte(c.src)); err != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEveryCodeHasWords(t *testing.T) {
	for code, m := range messages {
		if f := (&Failure{Code: code}); f.Message() == "" || m == "" {
			t.Error(code)
		}
	}
}
