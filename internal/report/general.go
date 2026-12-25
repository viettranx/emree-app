package report

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"localai/internal/lang"
)

// The template for any table: code looks at the columns and picks the blocks. No model takes part.

const general = "bang-bat-ky"

const (
	mostSums   = 4  // numbers added up as figures
	mostGroups = 3  // columns the first number is divided by
	mostShown  = 8  // columns of the table of rows
	widestDim  = 30 // different values of a column that still makes groups
)

// notToAdd are names and roles of numbers whose sum means nothing.
var (
	notToAdd     = []string{"price", "unit_cost", "hour", "progress", "score", "min_stock", "duration", "standard_days", "balance", "opening"}
	notToAddName = []string{"stt", "so thu tu", "id", "ma", "nam", "thang", "ngay", "tuoi", "don gia", "gia", "ty le", "phan tram", "diem", "sdt", "dien thoai", "so dien thoai", "nam sinh", "rate", "price", "ctr", "cpc", "cpm", "roas",
		"number", "code", "year", "month", "day", "age", "unit price", "score", "rating", "rank", "row", "phone", "phone number"}
	notToAddWord = []string{"ty le", "don gia", "rate", "percent", "percentage", "ratio", "average", "unit price", "unit cost"} // also inside a longer name
	moneyName    = []string{"tien", "doanh thu", "chi phi", "luong", "thanh tien", "gia tri", "loi nhuan", "cong no", "vnd",
		"amount", "revenue", "cost", "costs", "expense", "expenses", "salary", "wages", "pay", "profit", "income", "budget", "spend", "spent", "debt"}
	timeWord  = []string{"hour", "hours", "minutes", "days", "time"} // "Hours spent" is no money
	strongest = []string{"amount", "line_amount", "income", "expense", "spend", "gross", "remaining", "actual", "budget", "stock_value", "net_pay", "paid", "cost", "quantity", "on_hand"}
)

type trait struct {
	ref, name string // the role, or "@" and the name
	kind      string
	money     bool
	sum       float64
	values    int // different texts
}

// For returns the template with its blocks chosen for the tables. Every other template stays as it is.
func (t Template) For(tables map[string]Source) (Template, map[string]Source) {
	if !t.Auto && t.Base != general || len(t.Tables) == 0 {
		return t, tables
	}
	src, ok := tables[t.Tables[0].ID]
	if !ok {
		return t, tables
	}
	src.Roles = maps.Clone(src.Roles)
	if src.Roles == nil {
		src.Roles = map[string]string{}
	}
	cols := profile(src.Table, src.Roles)
	day := ""
	if src.Roles["day"] == "" { // whatever the day is called, the period is cut by it
		for _, c := range cols {
			if c.kind == isDate {
				for role, name := range src.Roles {
					if name == c.name {
						delete(src.Roles, role)
					}
				}
				src.Roles["day"] = c.name
				break
			}
		}
	}
	if src.Roles["day"] != "" {
		day = "day"
	}
	if !t.Auto { // its blocks were chosen before, and changed by a person since
		tables = maps.Clone(tables)
		tables[t.Tables[0].ID] = src
		return t, tables
	}
	t.Auto, t.Blocks = false, nil
	var sums, dims []trait
	for _, c := range cols {
		switch {
		case numeric(c.kind) && c.sum != 0:
			sums = append(sums, c)
		case c.kind == isText && c.values >= 2 && c.values <= widestDim && c.values*3 <= len(src.Rows)*2:
			dims = append(dims, c)
		}
	}
	slices.SortStableFunc(sums, func(a, b trait) int {
		rank := func(c trait) int {
			if i := slices.Index(strongest, c.ref); i >= 0 {
				return i
			}
			return len(strongest) + btoi(!c.money)
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(math.Abs(b.sum), math.Abs(a.sum)))
	})
	slices.SortStableFunc(dims, func(a, b trait) int { return cmp.Compare(a.values, b.values) })
	sums, _ = cut(sums, mostSums)

	rows := Measure{Op: "count", Label: own("Số dòng")}
	main := rows
	figures := Step{ID: "b1", Kind: KindFigures}
	for i, c := range sums {
		m := c.measure()
		if m.Trend = i == 0; i == 0 {
			main = c.measure()
		}
		figures.Figures = append(figures.Figures, m)
	}
	figures.Figures = append(figures.Figures, rows)
	t.Blocks = append(t.Blocks, figures, Step{ID: "b2", Kind: KindText, Title: own("Nhận xét"), Field: "remark"})
	used := map[string]bool{src.Roles[day]: true}
	if day != "" {
		over := Step{ID: "b3", Kind: KindChart, Title: lang.T("%s theo thời gian", main.Label), Measure: main, By: List{day}, Half: true}
		if i := slices.IndexFunc(dims, func(c trait) bool { return c.values <= 5 }); i >= 0 {
			over.Form, over.Split = "stack", List{dims[i].ref}
			over.Title = fmt.Sprintf(lang.As("split", "%s và %s"), over.Title, small(dims[i].name))
			used[dims[i].name] = true
		}
		t.Blocks = append(t.Blocks, over)
	}
	shown, _ := cut(dims, mostGroups)
	for _, c := range shown {
		used[c.name] = true
		t.Blocks = append(t.Blocks, Step{ID: "c" + count(len(t.Blocks)), Kind: KindChart, Title: lang.T("%s theo %s", main.Label, small(c.name)), Measure: main, By: List{c.ref}, Top: 8, Half: true})
	}
	list := Step{ID: "rows", Kind: KindTable, Title: lang.T("Những dòng đầu của bảng"), Limit: 10}
	if len(sums) > 0 {
		list.Title, list.Sort = lang.T("Dòng có %s lớn nhất", small(sums[0].name)), "-"+sums[0].ref
	}
	for _, c := range cols {
		if len(list.Columns) < mostShown {
			used[c.name] = true
			if c.name == src.Roles["day"] {
				c.ref = "day"
			}
			list.Columns = append(list.Columns, Measure{Role: c.ref})
		}
	}
	if len(list.Columns) > 1 {
		t.Blocks = append(t.Blocks, list)
	}
	for _, c := range sums {
		used[c.name] = true
	}
	var rest []string
	for _, c := range src.Columns {
		if !used[c] {
			rest = append(rest, c)
		}
	}
	if len(rest) > 0 {
		src.Notices = append(slices.Clone(src.Notices), Notice{Check: "columns_left", Outcome: Say, Text: line(lang.T("Cột chưa dùng: %s.", strings.Join(rest, ", ")), maxCell)})
	}
	tables = maps.Clone(tables)
	tables[t.Tables[0].ID] = src
	return t, tables
}

func (c trait) measure() Measure {
	m := Measure{Of: []string{c.ref}, Label: c.name, Compare: "before"}
	if c.money {
		m.Unit = "đ"
	}
	return m
}

func (c trait) isMoney() bool {
	plain := plainName(c.name)
	return kindOf(c.ref) == isMoney || hasAny(plain, moneyName) && !hasAny(plain, timeWord)
}

// profile says what each column is. Numbers that cannot be added up are texts here, and make no groups.
func profile(t Table, of map[string]string) (out []trait) {
	role := map[string]string{}
	for r, c := range of {
		role[c] = r
	}
	for i, name := range t.Columns {
		c := trait{ref: cmp.Or(role[name], "@"+name), name: name, kind: look(t, i).kind()}
		plain := plainName(name)
		switch c.kind {
		case isNumber:
			c.money = c.isMoney()
			if slices.Contains(notToAdd, c.ref) || slices.Contains(notToAddName, plain) || strings.Contains(name, "%") || kindOf(c.ref) == isPercent || kindOf(c.ref) == isCode || hasAny(plain, notToAddWord) {
				c.kind = isCode
				break
			}
			for _, r := range t.Rows {
				if i < len(r) {
					v, _ := number(r[i])
					c.sum += v
				}
			}
		case isText:
			seen := map[string]bool{}
			for _, r := range t.Rows {
				if i < len(r) && !vacant(r[i]) && len(seen) <= widestDim {
					seen[strings.ToLower(textOf(r[i]))] = true
				}
			}
			c.values = len(seen)
		}
		out = append(out, c)
	}
	return out
}
