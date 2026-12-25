package assist

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"localai/internal/flow"
)

// kindWords are other words for the kinds of a field.
var kindWords = map[string]string{"chu": "text", "string": "text", "van ban": "text", "so": "number", "integer": "number", "float": "number", "so tien": "money", "tien": "money", "currency": "money",
	"ngay": "date", "ngay thang": "date", "datetime": "date", "lua chon": "choice", "select": "choice", "enum": "choice", "boolean": "bool", "co khong": "bool", "nhom": "group", "list": "group", "danh sach": "group", "table": "group", "object": "group"}

// fields reads what is to be taken or filled in. A field that was there keeps its id.
func fields(v any, old []flow.Field, simple bool) any {
	out := []flow.Field{}
	for i, x := range listOf(v, true) {
		m, ok := x.(map[string]any)
		if !ok {
			m = map[string]any{"title": x}
		}
		title, _ := m["title"].(string)
		if title == "" {
			title, _ = m["name"].(string)
		}
		if title == "" {
			title, _ = m["id"].(string)
		}
		id, _ := m["id"].(string)
		inner := m["fields"]
		if m["options"] != nil {
			m["options"] = listOf(m["options"], true)
		}
		m = map[string]any{"title": title, "kind": m["kind"], "id": id, "required": yes(m["required"]), "options": m["options"], "about": m["about"], "free": yes(m["free"])}
		kind, _ := m["kind"].(string)
		if k := kindWords[plain(kind)]; k != "" {
			kind = k
		}
		switch {
		case kind == "" && inner != nil:
			kind = "group"
		case kind == "" && m["options"] != nil:
			kind = "choice"
		case kind == "":
			kind = "text"
		case kind == "money" && simple:
			kind = "number"
		}
		m["kind"] = kind
		f, ok := typed[flow.Field](m).(flow.Field)
		if !ok {
			return nil
		}
		var before []flow.Field
		if n := slices.IndexFunc(old, func(o flow.Field) bool { return o.Title == title }); n >= 0 {
			f.ID, before = old[n].ID, old[n].Fields
		} else if f.ID == "" || strings.Trim(f.ID, idLetters) != "" || slices.ContainsFunc(old, func(o flow.Field) bool { return o.ID == f.ID }) {
			f.ID = "f_" + itoa(len(old)+i+1)
		}
		if kind == "group" {
			if f.Fields, ok = fields(inner, before, simple).([]flow.Field); !ok {
				return nil
			}
		}
		out = append(out, f)
	}
	return out
}

const idLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"

var operatorWords = map[string]string{"=": "eq", "==": "eq", "bang": "eq", "!=": "ne", "<>": "ne", "khac": "ne", ">": "gt", "lon hon": "gt", "<": "lt", "nho hon": "lt", "chua": "contains", "trong": "empty",
	"tong": "sum", "dem": "count", "trung binh": "avg", "average": "avg", "lon nhat": "max", "nho nhat": "min", "+": "add", "cong": "add", "-": "sub", "tru": "sub", "*": "mul", "nhan": "mul", "/": "div", "chia": "div", "%": "percent"}

func operator(m map[string]any) map[string]any {
	op, _ := m["op"].(string)
	if o := operatorWords[plain(op)]; o != "" {
		op = o
	}
	out := map[string]any{"op": op}
	for k, x := range m {
		if k != "op" {
			out[k] = x
		}
	}
	return out
}

// operators brings the words for comparing and counting into the ones of the app. One thing alone is a list of one.
func operators(v any) any {
	list := listOf(v, false)
	for i, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return nil
		}
		list[i] = operator(m)
	}
	return list
}

func calc(v any) any {
	if text, ok := v.(string); ok {
		_ = json.Unmarshal([]byte(text), &v) // anything else is refused below
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	m = operator(m)
	for _, side := range []string{"left", "right"} {
		switch x := m[side].(type) {
		case float64:
			m[side] = map[string]any{"number": x}
		case string:
			m[side] = map[string]any{"column": x}
			if n := number(x); n != nil {
				m[side] = map[string]any{"number": n}
			}
		}
	}
	return typed[flow.Calc](m)
}

func pairs(v any) any {
	m, ok := v.(map[string]any)
	if !ok || m["from"] != nil {
		return typed[[]flow.Pair](listOf(v, false))
	}
	out := []flow.Pair{}
	for from, to := range m { // {"a": "b"}
		out = append(out, flow.Pair{From: from, To: fmt.Sprint(to)})
	}
	slices.SortFunc(out, func(a, b flow.Pair) int { return strings.Compare(a.From, b.From) })
	return out
}
