package report

import (
	"encoding/json"
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"localai/internal/grounding"
	"localai/internal/lang"
)

func useEnglish(t *testing.T) {
	t.Helper()
	lang.Set(lang.English)
	t.Cleanup(func() {
		lang.Set(lang.Vietnamese)
		if left := lang.Missing(); len(left) > 0 {
			t.Errorf("without English: %q", left)
		}
	})
}

// people are the customers of the invented data whose names stay. The staff keep theirs too.
var people = []string{"Hạnh", "Phúc", "Ngân", "Tư", "Diệp", "Lâm", "Toàn", "Nhàn", "Quyên", "Vũ", "Hiền", "Thịnh", "MĐ"}

var (
	unseen = regexp.MustCompile(`(?s)<style.*?</style>`)
	money  = regexp.MustCompile(`đ(?:ồng)?(?:[^\p{L}]|$)`)
	marks  = regexp.MustCompile(`(?i)[ăâđêôơưàáảãạằắẳẵặầấẩẫậèéẻẽẹềếểễệìíỉĩịòóỏõọồốổỗộờớởỡợùúủũụừứửữựỳýỷỹỵ]`)
)

// notEnglish gives the lines of a text that are not English.
func notEnglish(text string) (out []string) {
	text = unseen.ReplaceAllString(html.UnescapeString(text), "")
	for _, name := range slices.Concat(exampleStaff, people) {
		text = strings.ReplaceAll(text, name, "")
	}
	for _, l := range regexp.MustCompile(`[<>\n]`).Split(text, -1) {
		if marks.MatchString(money.ReplaceAllString(l, " ")) {
			out = append(out, l)
		}
	}
	return out
}

func TestEveryPageIsEnglish(t *testing.T) {
	useEnglish(t)
	for _, x := range Templates() {
		in := exampleInput(t, x)
		book := Read(x, in.Tables, in.Today)
		for _, p := range []string{"", "all", "last_7", "last_quarter"} {
			for _, against := range []string{"", "year", "none"} {
				in.Period = Period{Preset: p, Compare: against}
				r := book.Build(x, in)
				words := Words(r)
				if wrong := grounding.New(words).Missing(words); len(wrong) > 0 {
					t.Errorf("%s: numbers of the page that the check does not know: %q", x.ID, wrong)
				}
				page := pageOfReport(t, r, Options{App: true})
				if !strings.Contains(page, `<html lang="en">`) {
					t.Error("the language of the page")
				}
				for _, text := range []string{page, words} {
					if l := notEnglish(text); len(l) > 0 {
						t.Errorf("%s %s: %q", x.ID, p, l[:min(5, len(l))])
					}
				}
			}
		}
		var fields []string
		for _, f := range x.Fields {
			fields = append(fields, f.Title, f.About)
		}
		look, _ := json.Marshal([]any{x.Name, x.About, x.Needs, x.Wants, fields, book.Look(x, in), book.Outline(x), book.Metrics(x), book.Groups(x, "")})
		if l := notEnglish(string(look)); len(l) > 0 {
			t.Errorf("%s: %q", x.ID, l)
		}
	}
}

func TestNumbersOfAnEnglishPage(t *testing.T) {
	useEnglish(t)
	for got, want := range map[string]string{
		Full(1_250_000, "đ"): "1,250,000 đ", Full(12.5, "%"): "12.5%", Full(1, "đơn"): "1 order", Full(48, "đơn"): "48 orders", Short(1_250_000_000, "đ"): "1.25B đ", Short(840_000_000, "đ"): "840M đ",
		Short(950_000, "đ"): "950,000 đ", brief(840_000_000, "đ"): "840M", Day("2026-12-24"): "24 Dec 2026", MonthOf("2026-12-24"): "Dec 2026",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// The names of columns are known in both languages, whatever the app speaks.
func TestAssignKnowsTheUsualEnglishNames(t *testing.T) {
	check := func() {
		for _, c := range []struct {
			template, columns string
			want              map[string]string
		}{
			{"kinh-doanh", "Date,Salesperson,Channel,Customer,Qty,Unit price,Total,Status,Branch", map[string]string{"day": "Date", "staff": "Salesperson", "channel": "Channel", "customer": "Customer", "quantity": "Qty", "price": "Unit price", "amount": "Total", "status": "Status", "branch": "Branch"}},
			{"kinh-doanh", "Invoice Date,Invoice Number,Client,Item,Units,Selling Price,Discount,Sales Amount,Location", map[string]string{"day": "Invoice Date", "order": "Invoice Number", "customer": "Client", "product": "Item", "quantity": "Units", "price": "Selling Price", "discount": "Discount", "amount": "Sales Amount", "branch": "Location"}},
			{"cong-no", "Customer,Invoice No,Invoice Date,Due Date,Amount,Paid,Balance", map[string]string{"partner": "Customer", "doc": "Invoice No", "day": "Invoice Date", "due": "Due Date", "amount": "Amount", "paid": "Paid", "remaining": "Balance"}},
			{"tai-chinh", "Date,Description,Category,Money in,Money out,Balance", map[string]string{"day": "Date", "note": "Description", "category": "Category", "income": "Money in", "expense": "Money out", "balance": "Balance"}},
			{"cong-viec", "Task,Assigned to,Due date,Status,% complete,Project", map[string]string{"task": "Task", "staff": "Assigned to", "due": "Due date", "status": "Status", "progress": "% complete", "project": "Project"}},
			{"ton-kho", "SKU,Product name,In stock,Reorder level,Unit cost,Warehouse,Supplier", map[string]string{"sku": "SKU", "product": "Product name", "on_hand": "In stock", "min_stock": "Reorder level", "unit_cost": "Unit cost", "branch": "Warehouse", "supplier": "Supplier"}},
			{"kinh-doanh", "Ngày,Nhân viên,Tên khách,SL,Doanh thu", map[string]string{"day": "Ngày", "staff": "Nhân viên", "customer": "Tên khách", "quantity": "SL", "amount": "Doanh thu"}},
		} {
			if got := tableOf(t, c.template).Assign(columns(c.columns), Choices{}).Roles; !maps.Equal(got, c.want) {
				t.Errorf("%s, %s: %v", lang.Code(), c.columns, got)
			}
		}
		for _, name := range []string{"Đơn giá", "Unit price"} {
			if id, _ := tableOf(t, "kinh-doanh").Role(name); id != "price" {
				t.Errorf("%s, %s is %q", lang.Code(), name, id)
			}
		}
	}
	check()
	useEnglish(t)
	check()
}

func TestStatesOfThePersonInBothLanguages(t *testing.T) {
	check := func() {
		sales, _ := Find("kinh-doanh")
		for _, state := range []string{"Đã hủy", "Cancelled", "Canceled"} {
			in := Input{Today: exampleDay, Period: Period{Preset: "all"}, Tables: map[string]Source{"sales": {Table: columns("d,a,s", []any{"2026-12-01", 100.0, "Hoàn thành"}, []any{"2026-12-02", 50.0, state}, []any{"2026-12-03", 7.0, "Paid"}),
				Roles: map[string]string{"day": "d", "amount": "a", "status": "s"}}}}
			if f := Build(sales, in).Blocks[0].Figures[0]; f.Value.V != 107 {
				t.Errorf("%s, %s: %v", lang.Code(), state, f.Value)
			}
		}
		tasks, _ := Find("cong-viec")
		for _, state := range []string{"Xong", "Done", "Completed"} {
			in := Input{Today: exampleDay, Tables: map[string]Source{"tasks": {Table: columns("t,h,s", []any{"A", "2026-12-01", state}, []any{"B", "2026-12-02", "Overdue"}), Roles: map[string]string{"task": "t", "due": "h", "status": "s"}}}}
			if f := Build(tasks, in).Blocks[0].Figures; f[1].Value.V != 1 {
				t.Errorf("%s, %s: %+v", lang.Code(), state, f)
			}
		}
	}
	check()
	useEnglish(t)
	check()
}

// The report of a ready workflow names this part in its instructions.
func TestTheHeadingAWorkflowSpeaksOf(t *testing.T) {
	useEnglish(t)
	x, _ := Find("cong-viec")
	if !slices.ContainsFunc(x.Blocks, func(s Step) bool { return s.Title == "Overdue tasks" }) {
		t.Error("no part is called Overdue tasks")
	}
}
