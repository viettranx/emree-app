package lang

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func useEnglish(t *testing.T) {
	t.Helper()
	Set(English)
	t.Cleanup(func() { Set(Vietnamese) })
}

func TestTheChosenLanguage(t *testing.T) {
	const vi = "Bạn chưa nhập nội dung."
	if T(vi) != vi || Code() != "vi" {
		t.Error("the app does not begin in Vietnamese")
	}
	useEnglish(t)
	if T(vi) != "You have not written anything yet." || Code() != "en" {
		t.Error(T(vi))
	}
	if T("Chưa có bản dịch %d", 2) != "Chưa có bản dịch 2" || !slices.Contains(Missing(), "Chưa có bản dịch %d") {
		t.Error("a text without English has to be shown and be found")
	}
}

func TestDataOfTheApp(t *testing.T) {
	const vi, en = "Bạn chưa nhập nội dung.", "You have not written anything yet."
	type inner struct{ Text string }
	type outer struct {
		List []inner
		Map  map[string]any
		Ptr  *inner
		Raw  json.RawMessage
		own  string
	}
	v := outer{[]inner{{vi}}, map[string]any{vi: []any{vi, 1.5}}, &inner{vi}, json.RawMessage(`{"a":"` + vi + `","n":10000000}`), vi}
	if got := Data(v); got.List[0].Text != vi {
		t.Error("Vietnamese was changed")
	}
	useEnglish(t)
	got := Data(v)
	if got.List[0].Text != en || got.Map[vi].([]any)[0] != en || got.Ptr.Text != en || string(got.Raw) != `{"a":"`+en+`","n":10000000}` || got.own != vi {
		t.Errorf("%+v %s", got, got.Raw)
	}
	if Data[any](nil) != nil {
		t.Error("nothing became something")
	}
	if v.List[0].Text != vi || v.Ptr.Text != vi {
		t.Error("the value that was given is changed")
	}
}

var (
	verb   = regexp.MustCompile(`%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([a-zA-Z%])`)
	filled = regexp.MustCompile(`\{(\w+)\}`)
	gap    = regexp.MustCompile(`\{\{\w+\}\}`) // shown to a model as it is, so its name may be English
)

// verbs lists which argument is written how, so that another order in English is no fault.
func verbs(s string) (out []string) {
	n := 0
	for _, m := range verb.FindAllStringSubmatch(s, -1) {
		if m[2] == "%" {
			continue
		}
		if n++; m[1] != "" {
			fmt.Sscan(m[1], &n)
		}
		out = append(out, fmt.Sprint(n, m[2]))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// A key that stands twice in a file would silently lose its first text.
func TestNoTextStandsTwiceInAFile(t *testing.T) {
	list, err := files.ReadDir("en")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		b, _ := files.ReadFile("en/" + f.Name())
		d, seen := json.NewDecoder(strings.NewReader(string(b))), map[any]bool{}
		_, _ = d.Token() // the bracket
		for d.More() {
			key, err := d.Token()
			if err != nil || seen[key] {
				t.Fatalf("%s: %v %v", f.Name(), key, err)
			}
			seen[key] = true
			_, _ = d.Token()
		}
	}
}

func TestTheEnglishTextsFitTheVietnameseOnes(t *testing.T) {
	for vi, en := range texts() {
		names := func(s string) []string {
			l := filled.FindAllString(gap.ReplaceAllString(s, ""), -1)
			slices.Sort(l)
			return slices.Compact(l)
		}
		switch {
		case strings.TrimSpace(en) == "":
			t.Errorf("%q has an empty translation", vi)
		case vietnamese(en):
			t.Logf("still Vietnamese, right only for names and examples: %q", en)
		case !slices.Equal(names(vi), names(en)):
			t.Errorf("%q and %q are filled in differently", vi, en)
		case strings.Contains(vi, "%") && !slices.Equal(verbs(vi), verbs(en)):
			t.Errorf("%q and %q take other arguments", vi, en)
		}
	}
}

func TestNumbersAndDays(t *testing.T) {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	write := func() []string {
		return []string{Number(1234567.5), Number(-1000), Rounded(12.50, 2), Rounded(999.999, 1), Fixed(1.5, 2), Fixed(-1234, 0), Day(day), ShortDay(day), Month(day)}
	}
	if got := write(); !slices.Equal(got, []string{"1.234.567,5", "-1.000", "12,5", "1.000", "1,50", "-1.234", "05/12/2026", "05/12", "12/2026"}) {
		t.Error(got)
	}
	useEnglish(t)
	if got := write(); !slices.Equal(got, []string{"1,234,567.5", "-1,000", "12.5", "1,000", "1.50", "-1,234", "5 Dec 2026", "5 Dec", "Dec 2026"}) {
		t.Error(got)
	}
}

func TestOneWordWithTwoMeanings(t *testing.T) {
	if As("kind", "chữ") != "chữ" {
		t.Error("Vietnamese was changed")
	}
	useEnglish(t)
	if As("kind", "chữ") != "text" || T("chữ") != "characters" || As("kind", "số") != "number" {
		t.Error(As("kind", "chữ"), T("chữ"), As("kind", "số"))
	}
}

func TestANameTheAppGaveInTheOtherLanguage(t *testing.T) {
	for _, x := range [][2]string{{"Tổng Tiền", "Total Tiền"}, {"Total Tiền", "Tổng Tiền"}, {"Chưa rõ", "Not stated"}, {"Tiền", "Tiền"}} {
		if !Same(x[0], x[1], "Tổng %s", "Đếm %s") {
			t.Error(x)
		}
	}
	if Same("Tổng Tiền", "Đếm Tiền", "Tổng %s", "Đếm %s") || Same("Tổng Tiền", "Total Số", "Tổng %s") || Same("Tổng ", "Tổng", "Tổng %s") {
		t.Error("two names are taken for one")
	}
}
