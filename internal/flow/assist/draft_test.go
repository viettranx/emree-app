package assist

import (
	"encoding/json"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/llm"
)

func (b *bench) draft(w flow.Workflow) *draft { return newDraft(b.known(), copyOf(&w)) }

func (d *draft) do(t *testing.T, name, words string) string {
	t.Helper()
	a := args{}
	if err := decode(words, &a); err != nil {
		t.Fatal(err)
	}
	s, err := d.use(name, a, &Step{})
	if err != nil {
		return told(err)
	}
	return s
}

func TestGoesIntoAWire(t *testing.T) {
	d := start(t).draft(start(t).ready("meeting-minutes"))
	d.do(t, "add_node", `{"type":"Chờ tôi xem","title":"Xem lại","after":"form","before":"file"}`)
	if w := wires(d.now); !strings.Contains(w, "form.t>check_1.v") || !strings.Contains(w, "check_1.o>file.t") || strings.Contains(w, "form.t>file.t") || !strings.Contains(w, "facts.r>file.b") {
		t.Fatal(w)
	}
	if c := d.changes(); len(c) != 1 || c[0].Kind != "add" || !free(d.now, node(d.now, "check_1")) {
		t.Errorf("%+v", c)
	}
	// A second wire into a port for one thing takes the place of the first.
	if s := d.do(t, "connect", `{"from":"sum.o","to":"file.t"}`); !strings.Contains(s, "check_1.o>file.t đã được thay") {
		t.Error(s)
	}
	if s := d.do(t, "connect", `{"from":"file.f","to":"media"}`); !strings.HasPrefix(s, "Lỗi") {
		t.Error(s)
	}
	if s := d.do(t, "connect", `{"from":"file","to":"file"}`); !strings.HasPrefix(s, "Lỗi") {
		t.Error(s)
	}
	// A node that comes without a wire moves to its source with the first one.
	d.do(t, "add_node", `{"type":"ai.fix","title":"Soát thêm"}`)
	d.do(t, "connect", `{"from":"write.t","to":"fix_1"}`)
	if n := node(d.now, "fix_1"); n.Pos[0] != node(d.now, "write").Pos[0]+column || !free(d.now, n) {
		t.Error("not beside its source", n.Pos)
	}
	now := d.now
	if s := d.do(t, "add_node", `{"type":"ai.ask","title":"Thư","settings":{"prompt":"Viết thư","length":"x"},"after":"sum"}`); !strings.HasPrefix(s, "Lỗi") || d.now != now {
		t.Error("half of a refused step stayed", s)
	}
}

func TestVariablesInTexts(t *testing.T) {
	d := start(t).draft(start(t).ready("meeting-minutes"))
	s := d.do(t, "add_node", `{"type":"ai.ask","title":"Thư mời","settings":{"prompt":"Viết thư về {{sum}} cho {{v_who}}, ngày {{date}}"},"before":"file.t"}`)
	if !strings.Contains(s, "ask_1.v_sum") || !strings.Contains(s, "ask_1.v_who") {
		t.Fatal("empty places were not told", s)
	}
	d.do(t, "connect", `{"from":"sum.o","to":"ask_1.v_sum"}`)
	if s = d.do(t, "connect", `{"from":"name.t","to":"ask_1.v_who"}`); !strings.Contains(s, "không có lỗi mới") {
		t.Fatal(s)
	}
	// Without the place in the text its wire goes too.
	d.do(t, "change_node", `{"node":"Thư mời","settings":{"prompt":"Viết thư về {{v_sum}}"}}`)
	if w := wires(d.now); strings.Contains(w, "v_who") || !strings.Contains(w, "ask_1.v_sum") || len(d.left()) != 0 {
		t.Error(w, d.left())
	}
	// What was there before keeps its look.
	d.do(t, "change_node", `{"node":"form","settings":{"template":"# {{Quyết định}}\n{{v_sum}}"}}`)
	if raw := string(node(d.now, "form").Params["template"]); raw != `[{"text":"# "},{"field":"Quyết định","empty":"Không có mục nào."},{"text":"\n"},{"var":"v_sum","label":"Tóm tắt"}]` {
		t.Error(raw)
	}
	if s = d.do(t, "change_node", `{"node":"sum","settings":{"prompt":"Đây là bản chép […]"}}`); !strings.HasPrefix(s, "Lỗi") {
		t.Error("a value that was cut was written back", s)
	}
}

func TestReadsLooseValues(t *testing.T) {
	b := start(t)
	d := b.draft(empty())
	for _, c := range []struct{ kind, setting, value, want string }{
		{"in.number", "default", `"5"`, `5`},
		{"in.number", "default", `"năm"`, ``},
		{"in.files", "types", `"Word, pdf"`, `["word","pdf"]`},
		{"in.files", "max", `"1000"`, ``},
		{"in.files", "required", `"không"`, `false`},
		{"in.choice", "options", `"Có, Không"`, ``},
		{"in.choice", "options", `"Có\nKhông"`, `["Có","Không"]`},
		{"in.text", "default", `5000000`, `"5000000"`},
		{"in.text", "default", `["a"]`, ``},
		{"table.filter", "when", `{"field":"Tổng tiền","op":">","value":100}`, `[{"field":"Tổng tiền","op":"gt","value":100}]`},
		{"table.filter", "when", `[{"field":"a","op":">=","value":1}]`, ``},
		{"table.sort", "by", `"Ngày"`, `[{"column":"Ngày"}]`},
		{"table.group", "sums", `[{"op":"tổng","column":"Tiền","x":1}]`, `[{"op":"sum","column":"Tiền"}]`},
		{"table.compute", "calc", `{"left":"Giá","op":"*","right":"1,1"}`, `{"left":{"column":"Giá"},"op":"mul","right":{"number":1.1}}`},
		{"table.columns", "rename", `{"a":"b"}`, `[{"from":"a","to":"b"}]`},
		{"ai.extract", "fields", `[{"name":"Hạng","options":"A, B"},{"title":"Dòng","kind":"danh sách","fields":["Tên"]}]`, `[{"id":"f_1","title":"Hạng","kind":"choice","options":["A","B"]},{"id":"f_2","title":"Dòng","kind":"group","fields":[{"id":"f_1","title":"Tên","kind":"text"}]}]`},
		{"ai.extract", "fields", `[{"title":"a","kind":"poem"}]`, ``},
	} {
		var v any
		if err := json.Unmarshal([]byte(c.value), &v); err != nil {
			t.Fatal(err)
		}
		m := b.known().kinds[c.kind]
		raw, err := d.read(d.now, m, setting(m, c.setting), v, nil)
		if string(raw) != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s %s: %s %v", c.setting, c.value, raw, err)
		}
	}
	if s := d.do(t, "change_node", `{"node":"nope","title":"x"}`); !strings.HasPrefix(s, "Lỗi") {
		t.Error(s)
	}
	d.do(t, "add_node", `{"type":"flow.item","title":"Món"}`)
	if s := d.do(t, "change_node", `{"node":"item_1","settings":{"n":3}}`); !strings.Contains(s, "which là nth") {
		t.Error("a setting that does nothing was taken", s)
	}
	if d.do(t, "change_node", `{"node":"item_1","settings":{"n":3,"which":"Thứ"}}`); string(node(d.now, "item_1").Params["n"]) != "3" {
		t.Error(node(d.now, "item_1"))
	}
}

func TestStrangeNodesStay(t *testing.T) {
	w, err := flow.Decode([]byte(`{"format":1,"id":"x","rev":3,"name":"n","nodes":[{"id":"a","type":"in.text@1","pos":[1,2],"run":{"retry":2},"color":"red"},{"id":"b","type":"odd.thing@9","params":{"path":"/x"},"pos":[300,2]},{"id":"c","type":"out.show@1","pos":[600,2]}],
		"edges":["a.t>b.i","b.o>c.v","a.t>ghost.i"],"notes":[{"text":"x","pos":[1,1]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	d := start(t).draft(*w)
	if s := d.do(t, "change_node", `{"node":"b","settings":{"path":"/y"}}`); !strings.HasPrefix(s, "Lỗi") {
		t.Error(s)
	}
	d.do(t, "disconnect", `{"from":"a.t","to":"ghost.i"}`)
	d.do(t, "change_node", `{"node":"c","title":"Kết quả cuối"}`)
	untouched(t, w, d.now, "c")
	if c := d.changes(); len(c) != 2 || c[0].Node != "a" || !c[0].Wired || c[1].Settings[0].Setting != "title" || len(d.now.Notes) != 1 {
		t.Errorf("%+v", c)
	}
	if strings.Contains(d.describe(d.now, 200), "/x") {
		t.Error("a value of a strange node was shown")
	}
}

func TestLongWorkBeginsAgainFromTheDraft(t *testing.T) {
	var calls []*llm.Call
	for range 6 {
		calls = append(calls, call("find_nodes", `{"words":"bảng"}`), call("add_node", `{"type":"in.text","title":"Ô nữa"}`))
	}
	b := start(t, calls...)
	b.model.Size = 3300
	a := b.ask(Question{Graph: b.ready("translate-documents"), Turns: []Turn{{Person: true, Text: strings.Repeat("cũ ", 400)}, {Text: "vâng"}}})
	if a.State != Done || len(a.Changes) != 6 {
		t.Fatalf("%+v %s", a.Failure, results(b.model))
	}
	again := false
	for _, r := range b.model.Asked {
		last := ""
		for _, m := range r.Messages {
			if m.Role == "user" {
				last = m.Content
			}
		}
		again = again || strings.Contains(last, "đang sửa dở") && strings.Contains(last, "text_1 | in.text")
	}
	if !again {
		t.Error("the window was never full; the test shows nothing")
	}
}
