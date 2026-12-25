package reports

import (
	"slices"
	"strings"

	"localai/internal/lang"
	"localai/internal/report"
)

var formNames = map[string]string{"auto": "tự động", "column": "cột", "stack": "cột chồng", "line": "đường", "bar": "thanh ngang", "share": "dải tỷ trọng", "donut": "hình tròn", "tree": "sơ đồ ô", "calendar": "lịch", "mirror": "cột hai chiều"}
var grainNames = map[string]string{"auto": "tự động", "day": "ngày", "week": "tuần", "month": "tháng", "quarter": "quý", "year": "năm"}

// tellChange says a change in words. Code writes it, so that what the person decides about is what really happened.
func tellChange(book *report.Book, before, after report.Template, c report.Change) string {
	find := func(t report.Template, id string) (report.Outline, int) {
		l := book.Outline(t)
		i := slices.IndexFunc(l, func(o report.Outline) bool { return o.ID == id })
		if i < 0 {
			return report.Outline{}, i
		}
		return l[i], i
	}
	role := func(id string) string { return inside(book.Name(after, id)) }
	was, _ := find(before, c.Block)
	is, at := find(after, c.Block)
	switch c.Op {
	case "title":
		return lang.T("Đổi tên «%s» thành «%s»", was.Title, is.Title)
	case "form":
		return lang.T("«%s»: đổi dạng thành %s", was.Title, lang.As("form", formNames[is.Form]))
	case "metric":
		for _, m := range book.Metrics(after) {
			if m.ID == is.Metric {
				return lang.T("«%s»: đổi số liệu thành %s", was.Title, m.Name)
			}
		}
		return lang.T("«%s»: đổi số liệu", was.Title)
	case "by":
		return lang.T("«%s»: chia theo %s", was.Title, role(is.By))
	case "split":
		return lang.T("«%s»: chia màu theo %s", was.Title, role(is.Split))
	case "grain":
		return lang.T("«%s»: chia theo thời gian: %s", was.Title, lang.As("grain", grainNames[is.Grain]))
	case "top":
		return lang.T("«%s»: hiện %d %s", was.Title, is.Top, lang.Count(is.Top, "mục"))
	case "half":
		if is.Half {
			return lang.T("«%s»: rộng nửa trang", was.Title)
		}
		return lang.T("«%s»: rộng cả trang", was.Title)
	case "hide":
		return lang.T("Ẩn «%s»", was.Title)
	case "show":
		return lang.T("Hiện lại «%s»", was.Title)
	case "move":
		return lang.T("Đưa «%s» tới vị trí %d", was.Title, at+1)
	case "add":
		for _, o := range book.Outline(after) {
			if _, i := find(before, o.ID); i < 0 {
				return lang.T("Thêm «%s»", o.Title)
			}
		}
		return lang.T("Thêm một biểu đồ")
	case "period":
		for _, p := range report.Presets() {
			if p.ID == after.Period.Preset {
				return lang.T("Kỳ mặc định: %s", lang.T(p.Name))
			}
		}
	case "filters":
		var l []string
		for _, id := range after.Filters {
			l = append(l, role(id))
		}
		if len(l) == 0 {
			return lang.T("Bộ lọc: tự động")
		}
		return lang.T("Bộ lọc: %s", strings.Join(l, ", "))
	case "accent":
		return lang.T("Đổi màu chính thành %s", after.Accent)
	}
	return lang.T("Đổi mẫu báo cáo")
}

// inside writes the name of a column inside a sentence.
func inside(name string) string {
	if lang.IsEnglish() { // "Order ID" is no "order id"
		return report.Small(name)
	}
	return strings.ToLower(name)
}
