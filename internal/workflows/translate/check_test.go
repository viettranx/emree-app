package translate

import (
	"slices"
	"strings"
	"testing"

	"localai/internal/llm"
	"localai/internal/parsers"
)

func TestMarksRoundTrip(t *testing.T) {
	pieces := []parsers.Piece{{Text: "Pay "}, {Text: "now", Mark: 1}, {Mark: 2, Atom: true}, {Text: " or later"}}
	for _, b := range []brackets{usual, other} {
		s := encode(pieces, b)
		if got, ok := decode(s, b, pieces); !ok || !slices.Equal(got, pieces) {
			t.Errorf("%s: %+v", s, got)
		}
	}
	for _, bad := range []string{"Pay now<2/>", "<1>now<2/>", "<1>now</1>", "<1>a</1><1>b</1><2/>", "<1>a</1><2/><3/>", "<1></1><2/>x", "<2>a</2><1/>", "<1>a</2><2/>"} {
		if _, ok := decode(bad, usual, pieces); ok {
			t.Errorf("%s was accepted", bad)
		}
	}
	if got, ok := decode("<2/> trả < 1 >ngay</ 1 >", usual, pieces); !ok || got[2].Text != "ngay" {
		t.Error("moved marks were refused", got)
	}
	if b, _ := pickBrackets([]parsers.Piece{{Text: "see <1> there"}}); b != other {
		t.Error("the text's own marks would be mixed up")
	}
}

func TestNumbers(t *testing.T) {
	for _, c := range []struct {
		from, a, to, b string
		ok             bool
	}{
		{"en", "Pay 1,234.56 USD", "vi", "Trả 1.234,56 USD", true},
		{"en", "Pay 1,234.56 USD", "vi", "Trả 1,234.56 USD", true},
		{"en", "Pay 1,234.56 USD", "vi", "Trả 1.234.56 USD", false},
		{"en", "Release v2.500", "vi", "Bản phát hành v2.500", true},
		{"vi", "Hai bên có năm ngày để trả lời", "en", "Both sides have 5 days to answer", true},
		{"vi", "Trong năm nay", "en", "Within 5 years", false},
		{"vi", "Hai mươi lăm người", "en", "25 people", true},
		{"en", "Pay 1,234 USD", "vi", "Trả 1.235 USD", false},
		{"en", "1.234 kg", "vi", "1234 kg", false},
		{"en", "1,234 kg", "vi", "1234 kg", true},
		{"vi", "1.500.000 đồng", "en", "1,500,000 dong", true},
		{"vi", "Doanh thu 2,5 tỷ đồng", "en", "Revenue of 2.5 billion dong", true},
		{"vi", "Doanh thu 2,5 tỷ đồng", "en", "Revenue of 2.5 million dong", false},
		{"vi", "Bảng 3 Tỷ lệ tăng", "en", "Table 3 Growth rate", true},
		{"en", "1,000,000 people", "vi", "1 triệu người", true},
		{"zh", "共3万人", "vi", "Tổng cộng 30.000 người", true},
		{"ja", "３千米を走る", "vi", "Chạy 3 km", true},
		{"en", "On December 22, 2026", "vi", "Ngày 22 tháng 12 năm 2026", true},
		{"en", "The price is high", "vi", "Giá là 500", false},
		{"en", "5 cats and 5 dogs", "vi", "5 con mèo và chó", false},
		{"en", "agent 007", "vi", "điệp viên 7", false},
		{"en", "05/03/2026", "vi", "5/3/2026", true},
		{"", "1,5", "vi", "1.5", true},
	} {
		if missing, added := checkNumbers(c.a, c.b, c.from, c.to); (len(missing) == 0 && !added) != c.ok {
			t.Errorf("%s -> %s: missing %v, added %v", c.a, c.b, missing, added)
		}
	}
}

func TestANumberCopiedInTheOldWritingIsRewritten(t *testing.T) {
	shipped := "The factory shipped 1,250 units in October 2026, up 12.5% from September."
	for _, c := range []struct{ from, original, to, said, want string }{
		{"en", shipped, "vi", "Nhà máy xuất 1,250 sản phẩm vào tháng 10 năm 2026, tăng 12.5% so với tháng 9.", "Nhà máy xuất 1.250 sản phẩm vào tháng 10 năm 2026, tăng 12,5% so với tháng 9."},
		{"en", shipped, "vi", "Nhà máy xuất 1,520 sản phẩm vào tháng 10 năm 2026, tăng 12.5% so với tháng 9.", ""}, // another number stays a mistake
		{"vi", "Giá bán: 2.500 USD/tấn, khối lượng 1.200 tấn.", "en", "Selling price: 2.500 USD/ton, quantity 1.200 tons.", "Selling price: 2,500 USD/ton, quantity 1,200 tons."},
		{"en", "The tank holds 1.250 litres of oil.", "vi", "Bể chứa 1.250 lít dầu.", "Bể chứa 1,250 lít dầu."}, // a little more than one litre
	} {
		got, p := check(llm.Answer{Text: c.said, Stop: llm.StopDone}, []parsers.Piece{{Text: c.original}}, ask{target: c.to}, c.from)
		if ok := len(p.codes) == 0; ok != (c.want != "") || ok && got[0].Text != c.want {
			t.Errorf("%s: %+v %v", c.said, got, p)
		}
	}
}

func TestDetect(t *testing.T) {
	for want, s := range map[string]string{
		"vi": "Hợp đồng này có hiệu lực kể từ ngày ký.", "en": "This contract is valid from the day it is signed.",
		"zh": "本合同自签字之日起生效。", "ja": "この契約は署名の日から有効です。", "ko": "이 계약은 서명일부터 유효합니다.", "": "Lorem ipsum dolor sit amet consectetur",
	} {
		if got := Detect(s); got != want {
			t.Errorf("%s: %q", s, got)
		}
	}
}

func TestCheck(t *testing.T) {
	original := []parsers.Piece{{Text: "The supplier shall deliver the goods to www.shop.vn within the time given in the order."}}
	good := "Nhà cung cấp phải giao hàng tới www.shop.vn trong thời hạn ghi trong đơn đặt hàng."
	a := ask{target: "vi", terms: []Term{{Source: "supplier", Target: "nhà cung cấp"}}}
	for name, c := range map[string]struct {
		text string
		stop llm.Stop
		want string
	}{
		"good":        {good, llm.StopDone, ""},
		"cut off":     {good, llm.StopLength, ProblemLength},
		"explanation": {good + "\n\nGhi chú: đây là bản dịch.", llm.StopDone, ProblemLength},
		"other link":  {strings.Replace(good, "shop", "evil", 1), llm.StopDone, ProblemLink},
		"term":        {strings.Replace(good, "Nhà cung cấp", "Bên bán", 1), llm.StopDone, ProblemTerm},
		"language":    {"Nhà cung cấp giao hàng tới www.shop.vn trong thời hạn within the order", llm.StopDone, ""},
		"english":     {"Supplier delivers the goods to www.shop.vn within the time given in the order", llm.StopDone, ProblemTerm + "," + ProblemLanguage},
		"empty":       {" ", llm.StopDone, ProblemLength + "," + ProblemTerm + "," + ProblemLink},
	} {
		_, p := check(llm.Answer{Text: c.text, Stop: c.stop}, original, a, "en")
		if got := strings.Join(p.codes, ","); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestFoundTerms(t *testing.T) {
	terms := []Term{{Source: "labour contract"}, {Source: "contract"}, {Source: "act"}, {Source: "合同"}}
	if got := found("The Labour Contract is valid", terms); len(got) != 1 || got[0].Source != "labour contract" {
		t.Error(got)
	}
	if got := found("本合同生效", terms); len(got) != 1 {
		t.Error(got)
	}
}

func TestSplit(t *testing.T) {
	p := []parsers.Piece{{Text: "One is 3.14. Two is "}, {Text: "bold text. Three", Mark: 1}, {Text: " ends 1.000.000."}}
	parts := split(p, 28)
	var all []string
	for _, x := range parts {
		all = append(all, encode(x, usual))
	}
	if got := strings.Join(all, "|"); got != "One is 3.14.|Two is <1>bold text.</1>|<1>Three</1> ends 1.000.000." {
		t.Error(got)
	}
}

func TestTemplates(t *testing.T) {
	m := templateFor("hy-mt3-7b-q4").build(ask{text: "Hello", target: "vi"})
	if len(m) != 1 || m[0].Role != "user" || m[0].Content != "Translate the following text into Vietnamese. Note that you should only output the translated result without any additional explanation:\n\nHello" {
		t.Errorf("%+v", m)
	}
	if templateFor("sea-lion-v5-9b-q4").version != "general/2" {
		t.Error("wrong template")
	}
}
