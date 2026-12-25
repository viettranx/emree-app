package nodes

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"localai/internal/flow"
)

// direct runs one node with its defaults filled in, as the engine does.
func direct(t *testing.T, d flow.Definition, params string, in map[string]flow.Value) (map[string]flow.Value, string) {
	t.Helper()
	r, err := flow.NewRegistry(d)
	if err != nil {
		t.Fatal(err)
	}
	n := flow.Node{ID: "n", Type: d.Type + "@1"}
	if err := json.Unmarshal([]byte(params), &n.Params); err != nil {
		t.Fatal(params, err)
	}
	raw, ok := r.Settings(n)
	s := flow.Settings(raw)
	for id := range n.Params {
		if !ok || !s.Has(id) {
			t.Fatal("the setting was refused:", id)
		}
	}
	res, err := d.Run(t.Context(), &flow.Call{Settings: s, In: in, Try: 1})
	if f := (*flow.Failure)(nil); errors.As(err, &f) {
		return nil, f.Code
	} else if err != nil {
		t.Fatal(err)
	}
	return res, ""
}

func tableOf(t *testing.T, raw string) flow.Value {
	t.Helper()
	v, ok := flow.NewValue(flow.Table, json.RawMessage(raw))
	if !ok {
		t.Fatal("not a table:", raw)
	}
	return v
}

// lines writes a table shortly: "a,b/1,2".
func lines(v flow.Value) string {
	g, ok := v.Grid()
	if !ok {
		return "-"
	}
	out := []string{strings.Join(g.Columns, ",")}
	for _, r := range g.Rows {
		var cells []string
		for _, c := range r {
			cells = append(cells, cellText(c))
		}
		out = append(out, strings.Join(cells, ","))
	}
	return strings.Join(out, "/")
}

const sales = `{"columns":["ngay","khach","tien"],"rows":[["2026-11-30","An",100],["2026-12-01","Bình",50.5],["2026-12-20","an ",30],["2026-12-21","Bình",null],["2026-12-22","Đức",0.1]]}`

func TestTableNodes(t *testing.T) {
	for _, c := range []struct {
		name         string
		d            flow.Definition
		params, in   string
		want, failed string
	}{
		{"clean", tableClean(), `{"unique":["khach"],"case":"upper","case_columns":["khach"]}`, `{"columns":["khach","ngay"],"rows":[[" an  bình ","5/12/2026"],["",null],["An Bình","6/12/2026"],["Đức","7-12-26"]]}`, "khach,ngay/AN BÌNH,2026-12-05/ĐỨC,2026-12-07", ""},
		{"filter numbers", tableFilter(), `{"when":[{"field":"tien","op":"gt","value":30}]}`, sales, "ngay,khach,tien/2026-11-30,An,100/2026-12-01,Bình,50.5", ""},
		{"filter days", tableFilter(), `{"when":[{"field":"Ngay","op":"lt","value":"2026-12-01"}]}`, sales, "ngay,khach,tien/2026-11-30,An,100", ""},
		{"filter without the column", tableFilter(), `{"when":[{"field":"gia","op":"lt","value":1}]}`, sales, "", "column_gone"},
		{"sort, empty cells last", tableSort(), `{"by":[{"column":"khach"},{"column":"tien","desc":true}],"top":4}`, sales, "ngay,khach,tien/2026-11-30,An,100/2026-12-20,an ,30/2026-12-01,Bình,50.5/2026-12-21,Bình,", ""},
		{"columns", tableColumns(), `{"keep":["tien","khach"],"rename":[{"from":"tien","to":"Số tiền"}]}`, `{"columns":["ngay","khach","tien"],"rows":[["x","An",1]]}`, "Số tiền,khach/1,An", ""},
		{"columns with one name twice", tableColumns(), `{"rename":[{"from":"tien","to":"khach"}]}`, sales, "", "column_twice"},
		{"compute", tableCompute(), `{"name":"thuế","calc":{"left":{"column":"tien"},"op":"mul","right":{"number":0.08}},"round":"-2"}`, `{"columns":["tien"],"rows":[[100],[null],[33.33]]}`, "tien,thuế/100,8/,/33.33,2.67", ""},
		{"compute thousands", tableCompute(), `{"name":"x","calc":{"left":{"column":"a"},"op":"add","right":{"column":"b"}},"round":"3"}`, `{"columns":["a","b"],"rows":[[1200,350]]}`, "a,b,x/1200,350,2000", ""},
		{"compute, nothing by zero", tableCompute(), `{"name":"x","calc":{"left":{"column":"a"},"op":"div","right":{"column":"b"}}}`, `{"columns":["a","b"],"rows":[[1,0]]}`, "a,b,x/1,0,", ""},
		{"compute with texts", tableCompute(), `{"name":"x","calc":{"left":{"column":"khach"},"op":"add","right":{"number":1}}}`, sales, "", "column_numbers"},
		{"group by month", tableGroup(), `{"by":["ngay"],"sums":[{"op":"sum","column":"tien","name":"tong"},{"op":"count","column":"tien"}],"order":"name","total":true}`, sales, "ngay,tong,Đếm tien/11/2026,100,1/12/2026,80.6,3/Tổng cộng,180.6,4", ""},
		{"group by name, largest first", tableGroup(), `{"by":["khach"],"sums":[{"op":"avg","column":"tien"}]}`, sales, "khach,Trung bình tien/An,65/Bình,50.5/Đức,0.1", ""},
		{"group, texts cannot be added", tableGroup(), `{"by":["ngay"],"sums":[{"op":"sum","column":"khach"}]}`, sales, "", "column_numbers"},
		{"pivot", tablePivot(), `{"rows":["khach"],"columns":["ngay"],"sums":[{"op":"sum","column":"tien"}]}`, sales, "khach,11/2026,12/2026,Tổng cộng/An,100,30,130/Bình,,50.5,50.5/Đức,,0.1,0.1/Tổng cộng,100,80.6,180.6", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, code := direct(t, c.d, c.params, map[string]flow.Value{"b": tableOf(t, c.in)})
			if code != c.failed {
				t.Fatalf("failed with %q, want %q", code, c.failed)
			}
			if got := lines(res["o"]); code == "" && got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestJoin(t *testing.T) {
	bank := `{"columns":["so","ngay","tien","ten"],"rows":[["c1","2026-12-01",500,"Cty An Phát"],["c2","2026-12-05",500,"Đức Minh"],["c3","2026-12-09",70,"Kho 1"]]}`
	book := `{"columns":["ma","ngay","so_tien","ten"],"rows":[["b1","2026-12-06",500,"Duc  Minh"],["b2","2026-12-02",501,"Công ty An Phat"],["b3","2026-12-09",70,"Kho 2"]]}`
	for _, c := range []struct{ name, params, o, x, y string }{
		{"days and money may be off", `{"on":[{"from":"ngay","to":"ngay"},{"from":"tien","to":"so_tien"}],"money_off":1}`,
			"so,ngay,tien,ten,ma,so_tien,ten (B)/c1,2026-12-01,500,Cty An Phát,b2,501,Công ty An Phat/c2,2026-12-05,500,Đức Minh,b1,500,Duc  Minh/c3,2026-12-09,70,Kho 1,b3,70,Kho 2", "so,ngay,tien,ten", "ma,ngay,so_tien,ten"},
		{"exact, all rows stay", `{"on":[{"from":"tien","to":"so_tien"}],"keep":"all"}`,
			"so,ngay,tien,ten,ma,ngay (B),so_tien,ten (B)/c1,2026-12-01,500,Cty An Phát,b1,2026-12-06,500,Duc  Minh/c2,2026-12-05,500,Đức Minh,,,,/c3,2026-12-09,70,Kho 1,b3,2026-12-09,70,Kho 2/,,501,,b2,2026-12-02,501,Công ty An Phat",
			"so,ngay,tien,ten/c2,2026-12-05,500,Đức Minh", "ma,ngay,so_tien,ten/b2,2026-12-02,501,Công ty An Phat"},
		{"names that are alike", `{"on":[{"from":"ten","to":"ten"}],"alike":true}`,
			"so,ngay,tien,ten,ma,ngay (B),so_tien/c2,2026-12-05,500,Đức Minh,b1,2026-12-06,500", "so,ngay,tien,ten/c1,2026-12-01,500,Cty An Phát/c3,2026-12-09,70,Kho 1", "ma,ngay,so_tien,ten/b2,2026-12-02,501,Công ty An Phat/b3,2026-12-09,70,Kho 2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, code := direct(t, tableJoin(), c.params, map[string]flow.Value{"a": tableOf(t, bank), "b": tableOf(t, book)})
			if code != "" {
				t.Fatal(code)
			}
			for port, want := range map[string]string{"o": c.o, "x": c.x, "y": c.y} {
				if got := lines(res[port]); got != want {
					t.Errorf("%s\ngot  %s\nwant %s", port, got, want)
				}
			}
		})
	}
	// Two equal payments need two rows in the book, unless the book is a list to look things up in.
	twice := map[string]flow.Value{"a": tableOf(t, `{"columns":["k"],"rows":[["x"],["X"]]}`), "b": tableOf(t, `{"columns":["k","v"],"rows":[["x",1]]}`)}
	res, _ := direct(t, tableJoin(), `{"on":[{"from":"k","to":"k"}]}`, twice)
	if got := lines(res["x"]); got != "k/X" {
		t.Error(got)
	}
	res, _ = direct(t, tableJoin(), `{"on":[{"from":"k","to":"k"}],"once":false}`, twice)
	if got := lines(res["o"]); got != "k,v/x,1/X,1" {
		t.Error(got)
	}
}

func TestAnExactPairIsNotTakenAway(t *testing.T) {
	res, _ := direct(t, tableJoin(), `{"on":[{"from":"t","to":"t"}],"money_off":5}`, map[string]flow.Value{
		"a": tableOf(t, `{"columns":["n","t"],"rows":[["close",98],["same",100]]}`), "b": tableOf(t, `{"columns":["t","m"],"rows":[[100,"b1"]]}`)})
	if got := lines(res["o"]); got != "n,t,m/same,100,b1" {
		t.Error(got)
	}
}

func TestListsAndTables(t *testing.T) {
	b := start(t)
	run := b.begin(`{"a":["x","y","bad"]}`, `{"id":"a","type":"in.choice@1","params":{"options":["x","y","bad"],"multiple":true}},{"id":"m","type":"text.template@1","params":{"template":[{"var":"v_a"}]}},
		{"id":"i","type":"flow.if@1","params":{"when":[{"op":"ne","value":"bad"}]}},{"id":"v","type":"flow.value@1","params":{"value":"t"}},{"id":"s","type":"table.setcol@1","params":{"column":"kq"}},`+showZ+`,
		{"id":"f","type":"table.fromlist@1","params":{"columns":["k","n"]}},{"id":"r","type":"table.rows@1"},{"id":"p","type":"fake.table@1"}`,
		"a.t>m.v_a", "m.t>i.v", "i.y>s.v", "p.b>r.b", "r.r>f.r", "f.b>s.b", "s.o>z.v")
	b.until(run, "done")
	if got := b.shows(run, "z"); got != `{"columns":["k","n","kq"],"rows":[["a",1,"x"],["b",2,"y"],["c",3,null]]}` {
		t.Error(got)
	}
	a, c := tableOf(t, `{"columns":["k","n"],"rows":[["a",1]]}`), tableOf(t, `{"columns":["N","z"],"rows":[[2,true]]}`)
	res, err := tableAppend().Run(t.Context(), &flow.Call{Settings: flow.Settings{"by_name": []byte("true"), "source": []byte("true")}, In: map[string]flow.Value{"b": flow.ListValue(a, c)}, From: map[string][]string{"b": {"Một", "Hai"}}})
	if err != nil || lines(res["o"]) != "k,n,z,Bảng gốc/a,1,,Một/,2,Có,Hai" {
		t.Error(lines(res["o"]), err)
	}
}

func TestNumbersAndDatesInFiles(t *testing.T) {
	for _, c := range []struct{ name, csv, params, want string }{
		{"Vietnamese", "ngày;tiền;mã;sđt\n22/12/2026;1.250.000,5;007;0901234567\n1/2/26;12 đ;x;+84 90\n", `{}`, "ngày,tiền,mã,sđt/2026-12-22,1250000.5,007,0901234567/2026-02-01,12,x,+84 90"},
		{"English", "d,v\n12/22/2026,\"1,250.5\"\n01/02/2026,2.25\n", `{"dates":"month"}`, "d,v/2026-12-22,1250.5/2026-01-02,2.25"},
		{"one point is for thousands here", "v\n1.234\n5.000\n", `{}`, "v/1234/5000"},
		{"unless the person says so", "v\n1.234\n5.000\n", `{"decimal":"en"}`, "v/1.234/5"},
		{"mixed column", "v\n10\n20\nchưa có\n", `{}`, "v/10/20/chưa có"},
		{"head found below a title", "Báo cáo\n\na,b,c\n1,2,3\n", `{}`, "a,b,c/1,2,3"},
		{"head further down, last row left out", "Báo cáo\n\na,a,\n1,2,3\nTổng,2,3\n", `{"header":3,"skip_last":1}`, "a,a (2),Cột 3/1,2,3"},
	} {
		sheets, err := readCSV([]byte(c.csv))
		if err != nil {
			t.Fatal(c.name, err)
		}
		r, _ := flow.NewRegistry(tableRead(nil))
		n := flow.Node{Type: "table.read@1"}
		_ = json.Unmarshal([]byte(c.params), &n.Params)
		raw, _ := r.Settings(n)
		s := flow.Settings(raw)
		g, err := sheetGrid(sheets[0], int(s.Number("header")), int(s.Number("skip_last")))
		if err != nil {
			t.Fatal(c.name, err)
		}
		kinds(g, s.Text("decimal"), s.Text("dates") == "month", false)
		v, _ := flow.TableValue(g)
		if got := lines(v); got != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestTheFileOfEachRow(t *testing.T) {
	record := func(s string) flow.Value { v, _ := flow.NewValue(flow.JSON, json.RawMessage(s)); return v }
	file := func(name string) flow.Value {
		return flow.Value{Kind: flow.File, Data: json.RawMessage(`{"id":"` + strings.Repeat("a", 64) + `","name":"` + name + `","size":1}`)}
	}
	in := map[string]flow.Value{
		"r": flow.ListValue(record(`{"n":1,"Tệp":"x"}`), flow.Value{Gap: flow.GapFailed}, record(`[{"n":2},{"n":3}]`)),
		"f": flow.ListValue(file("a.pdf"), file("b.pdf"), file("c.pdf")),
	}
	res, code := direct(t, tableFromList(), `{}`, in)
	if got := lines(res["b"]); code != "" || got != "Tệp (2),Tệp,n/a.pdf,x,1/c.pdf,,2/c.pdf,,3" {
		t.Error(got, code)
	}
	if res, _ = direct(t, tableFromList(), `{"columns":["n"],"file_column":"Nguồn"}`, in); lines(res["b"]) != "Nguồn,n/a.pdf,1/c.pdf,2/c.pdf,3" {
		t.Error(lines(res["b"]))
	}
	in["f"] = flow.ListValue(file("a.pdf"))
	if _, code = direct(t, tableFromList(), `{}`, in); code != "list_length" {
		t.Error(code)
	}
}

func TestNoTableOfNothing(t *testing.T) {
	b := start(t)
	run := b.begin("", `{"id":"p","type":"fake.table@1"},{"id":"r","type":"table.rows@1"},{"id":"i","type":"flow.if@1","params":{"when":[{"field":"k","op":"eq","value":"nobody"}]}},{"id":"f","type":"table.fromlist@1","params":{"columns":["k"]}},`+showZ,
		"p.b>r.b", "r.r>i.v", "i.y>f.r", "f.b>z.v")
	v := b.until(run, "done")
	for _, n := range v.Nodes {
		if n.Node == "f" && n.State != "skipped" {
			t.Errorf("%+v", n)
		}
	}
}
