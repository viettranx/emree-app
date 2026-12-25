package reports

import (
	"encoding/json"
	"strconv"
	"strings"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/report"
)

type toolArgs struct {
	N      int      `json:"n"`
	To     int      `json:"to"`
	Title  string   `json:"title"`
	Form   string   `json:"form"`
	Metric string   `json:"metric"`
	By     string   `json:"by"`
	Split  string   `json:"split"`
	Grain  string   `json:"grain"`
	Top    int      `json:"top"`
	Half   *bool    `json:"half"`
	Period string   `json:"period"`
	Roles  []string `json:"roles"`
	Accent string   `json:"accent"`
}

// use does what the model asked for. Every tool is made of the same changes a person makes.
func (w *helper) use(c llm.Call) (string, error) {
	var a toolArgs
	if len(c.Args) > 4096 || c.Args != "" && json.Unmarshal([]byte(c.Args), &a) != nil {
		return "", refuse("Lệnh viết sai. Hãy gọi lại cho đúng.")
	}
	id := ""
	if a.N > 0 && a.N <= len(w.now.Blocks) {
		id = w.now.Blocks[a.N-1].ID
	}
	var list []report.Change
	one := func(op, value string) {
		if value != "" {
			list = append(list, report.Change{Op: op, Block: id, Value: value})
		}
	}
	switch c.Name {
	case "list_blocks":
		return w.list(), nil
	case "change_block":
		one("metric", a.Metric)
		one("by", a.By)
		one("form", a.Form)
		one("split", a.Split)
		one("grain", a.Grain)
		if a.Top > 0 {
			one("top", strconv.Itoa(a.Top))
		}
		if a.Half != nil {
			one("half", strconv.FormatBool(*a.Half))
		}
		one("title", a.Title)
	case "move_block":
		list = []report.Change{{Op: "move", Block: id, To: a.To - 1}}
	case "hide_block", "show_block":
		list = []report.Change{{Op: strings.TrimSuffix(c.Name, "_block"), Block: id}}
	case "add_block":
		if id == "" && len(w.now.Blocks) > 0 {
			id = w.now.Blocks[len(w.now.Blocks)-1].ID
		}
		list = []report.Change{{Op: "add", Block: id, Metric: a.Metric, By: a.By, Form: a.Form, Value: a.Title}}
	case "set_period":
		one("period", a.Period)
	case "set_filter":
		list = []report.Change{{Op: "filters", Value: strings.Join(a.Roles, ",")}}
	case "set_look":
		one("accent", a.Accent)
	default:
		return "", refuse("Không có công cụ này.")
	}
	if len(list) == 0 {
		return "", refuse("Lệnh chưa ghi cần đổi gì.")
	}
	next, touched, said := w.now, w.touched, []string{}
	for _, x := range list { // all of a call, or nothing of it
		after, err := w.book.With(next, x)
		if err != nil {
			return "", err
		}
		if body(after) != body(next) {
			said = append(said, tellChange(w.book, next, after, x))
		}
		if next = after; x.Block != "" {
			touched = x.Block
		}
	}
	if len(said) == 0 {
		return "", refuse("Phần này vốn đã như vậy, không có gì thay đổi.")
	}
	w.now, w.touched, w.changes = next, touched, append(w.changes, said...)
	return lang.T("Đã đổi: %s.", strings.Join(said, "; ")), nil
}

func helperTools() []llm.Tool {
	tool := func(name, about, props string, required ...string) llm.Tool {
		need, _ := json.Marshal(list(required))
		return llm.Tool{Name: name, Description: lang.T(about), Parameters: json.RawMessage(`{"type":"object","properties":{` + props + `},"required":` + string(need) + `}`)}
	}
	prop := func(name, kind, about string) string {
		return `"` + name + `":{"type":"` + kind + `","description":"` + lang.T(about) + `"}`
	}
	n := prop("n", "integer", "Số thứ tự của phần")
	const form = `"form":{"type":"string","enum":["auto","column","stack","line","bar","share","donut","tree","calendar","mirror"]}`
	what := prop("metric", "string", "Mã số liệu") + `,` + prop("by", "string", "Mã cột để chia theo") + `,` + form + `,"title":{"type":"string"}`
	return []llm.Tool{
		tool("list_blocks", "Xem các phần của báo cáo và các mã dùng được", ""),
		tool("change_block", "Đổi một phần. Chỉ ghi điều cần đổi", n+`,`+what+`,`+prop("split", "string", "Mã cột để chia màu")+`,"grain":{"type":"string","enum":["auto","day","week","month","quarter","year"]},`+prop("top", "integer", "Số mục hiện ra")+`,`+prop("half", "boolean", "true là nửa trang"), "n"),
		tool("move_block", "Đưa một phần tới chỗ khác", n+`,`+prop("to", "integer", "Số thứ tự mới"), "n", "to"),
		tool("hide_block", "Ẩn một phần", n, "n"),
		tool("show_block", "Hiện lại một phần đang ẩn", n, "n"),
		tool("add_block", "Thêm một biểu đồ, đứng sau phần n", n+`,`+what, "metric"),
		tool("set_period", "Đổi kỳ mặc định, ví dụ latest_month, last_month, this_quarter, all", `"period":{"type":"string"}`, "period"),
		tool("set_filter", "Chọn các cột để lọc", `"roles":{"type":"array","items":{"type":"string"}}`, "roles"),
		tool("set_look", "Đổi màu chính, viết như #1f5fa8", `"accent":{"type":"string"}`, "accent"),
	}
}
