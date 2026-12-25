package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"localai/internal/flow"
	"localai/internal/grounding"
	"localai/internal/lang"
	"localai/internal/llm"
)

func aiFix(source llm.Source) flow.Definition {
	return flow.Definition{
		Manifest: aiNode(flow.Manifest{Type: "ai.fix", Icon: "spell-check", Title: "Soát lại chữ", About: "Sửa lỗi, không thêm ý", Words: []string{"chính tả", "sửa lỗi"},
			Inputs:  append(one("t", "Chữ", flow.Transcript, flow.Text), ownWords()),
			Outputs: []flow.Output{{ID: "o", Title: "Đã soát", SameAs: "t"}, {ID: "c", Title: "Các chỗ đã sửa", Kind: flow.Table}},
			Settings: append([]flow.Setting{
				modelSetting(),
				{ID: "what", Title: "Sửa những gì", Control: flow.CtlMulti, Default: []string{"spelling", "signs", "misheard"}, Required: true,
					Options: options("spelling", "Chính tả", "signs", "Dấu câu", "capitals", "Viết hoa", "repeated", "Từ lặp", "misheard", "Từ nghe nhầm")},
				{ID: "words", Title: "Tên riêng, từ riêng", Control: flow.CtlRows, Max: num(100)},
			}, advanced(
				flow.Setting{ID: "most", Title: "Mức sửa tối đa", Hint: "Chỗ sửa đổi nhiều hơn mức này trong một câu sẽ bị bỏ qua", Control: flow.CtlSlider, Default: 20, Min: num(5), Max: num(50), Unit: "%"},
				toggle("numbers", "Không bao giờ đổi con số", true),
				flow.Setting{ID: "extra", Title: "Dặn thêm", Control: flow.CtlTextarea, Max: num(2000)},
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			in := c.In["t"]
			script, timed := in.Script()
			rows := strings.Split(in.Text(), "\n")
			if timed {
				rows = rows[:0]
				for _, l := range script.Lines {
					rows = append(rows, l.Text)
				}
			}
			words, err := wordsOf(c)
			if err != nil {
				return nil, err
			}
			f := &fixer{what: c.Settings.Rows("what"), most: c.Settings.Number("most") / 100, numbers: c.Settings.On("numbers"), extra: strings.TrimSpace(c.Settings.Text("extra")), heard: timed, own: map[string]bool{}}
			if len(words) > 0 {
				f.words = []material{{name: lang.T("Tên và từ riêng viết đúng"), text: strings.Join(words, "\n")}}
				for _, w := range strings.Fields(strings.Join(words, " ")) {
					f.own[bareWord(w)] = true
				}
			}
			for i, r := range rows {
				f.add(i, r)
			}
			if len(f.units) > 0 {
				t, release, err := open(ctx, source, c, lang.T(fixSystem), 4096)
				if err != nil {
					return nil, err
				}
				defer release()
				t.Schema = fixSchema
				f.talk = t
				if err := f.lookedAt(ctx, c); err != nil {
					return nil, err
				}
				f.keep = func(x looked) error { return c.Keep(ctx, x) }
				if err := f.all(c.Progress); err != nil {
					return nil, err
				}
			}
			fixed := f.rows(rows)
			place := lang.T("Dòng")
			if timed {
				place = lang.T("Giờ")
			}
			report := flow.Grid{Columns: []string{place, lang.T("Trước"), lang.T("Sau"), lang.T("Kết quả")}}
			for _, n := range f.notes {
				var where any = float64(n.Row + 1)
				if timed {
					where = script.Lines[n.Row].Clock()
				}
				report.Rows = append(report.Rows, []any{where, n.Before, n.After, n.What})
			}
			res, err := tables("c", report)
			if err != nil {
				return nil, err
			}
			if !timed {
				res["o"] = flow.TextValue(strings.Join(fixed, "\n"))
				return res, nil
			}
			for i, s := range fixed {
				if l := &script.Lines[i]; s != l.Text {
					if l.Heard == "" {
						l.Heard = l.Text
					}
					l.Text = s
				}
			}
			var ok bool
			if res["o"], ok = flow.ScriptValue(script); !ok {
				return nil, flow.Fail("unexpected")
			}
			return res, nil
		},
	}
}

const fixSystem = `Bạn soát lỗi cho chữ được máy chép lại hoặc gõ vội, và chỉ trả lời bằng JSON.
- Chỉ sửa chỗ chắc chắn sai. Dựa vào các câu xung quanh để biết đúng ra là chữ gì.
- Giữ nguyên ý, giọng nói và mọi con số. Không thêm ý, không tóm tắt, không viết lại cho hay hơn.
- Đọc từng dòng. Chữ nào đọc lên không có nghĩa trong câu thì thường là nghe nhầm: tìm chữ đọc gần giống mà hợp với câu và chủ đề. Không đoán ra thì bỏ qua.
- Mỗi chỗ sửa ghi số của dòng, “wrong” là vài chữ sai chép đúng như trong dòng, “right” là các chữ đó sau khi sửa. Chỉ ghi vài chữ quanh chỗ sai, không ghi cả dòng.
- Ví dụ: dòng “7| chiều nay kiểm khô xong thì báo” sửa bằng {"line":7,"wrong":"kiểm khô","right":"kiểm kho"}.
- Không có gì để sửa thì ghi danh sách rỗng.`

const topicAsk = `Đây là lời nói được máy chép lại, nhiều chữ bị nghe nhầm. Viết một câu cho biết mọi người đang bàn chuyện gì. Sau đó liệt kê nhiều nhất 30 từ chuyên môn, cụm từ hay gặp trong chuyện này mà bạn nhận ra, viết đúng chính tả, cách nhau bằng dấu phẩy. Chỉ ghi như vậy, không giải thích.`

var (
	fixSchema = json.RawMessage(`{"type":"object","properties":{"changes":{"type":"array","items":{"type":"object","properties":{"line":{"type":"integer"},"wrong":{"type":"string"},"right":{"type":"string"}},"required":["line","wrong","right"],"additionalProperties":false}}},"required":["changes"],"additionalProperties":false}`)
	fixWords  = map[string]string{"spelling": "lỗi chính tả", "signs": "dấu câu thiếu hoặc sai", "capitals": "chữ hoa đầu câu và tên riêng", "repeated": "từ bị lặp khi nói vấp", "misheard": "từ nghe nhầm thành từ khác có âm gần giống"}
)

const (
	unitLetters = 1500 // bytes; a longer row is looked at in parts
	partLines   = 20   // small models overlook more when there are more
	topicLines  = 40   // a shorter recording is seen whole anyway
	contextRows = 3
)

// unit is a row, or a part of a very long one. The spaces around it stay as they are.
type unit struct {
	row               int
	lead, text, trail string
	fixed             string
	done              bool
}

// note is a row of the report.
type note struct {
	Row    int    `json:"row"`
	Before string `json:"before"`
	After  string `json:"after"`
	What   string `json:"what"`
}

// looked is a stretch of units that is finished, from the unit From on.
type looked struct {
	From  int      `json:"from"`
	Fixed []string `json:"fixed"`
	Notes []note   `json:"notes"`
}

type fixer struct {
	*talk
	what    []string
	most    float64
	numbers bool
	extra   string
	words   []material
	own     map[string]bool // the single words of the names and terms
	topic   string          // what a recording is about, as the model took it
	said    string          // every word, to look up whether something was said elsewhere
	heard   bool            // a machine wrote the lines down from a recording
	units   []unit
	notes   []note
	lost    *flow.Failure // why the last part could not be looked at
	good    bool          // some part could
	keep    func(looked) error
}

// lookedAt puts in what an earlier try finished.
func (f *fixer) lookedAt(ctx context.Context, c *flow.Call) error {
	parts, err := c.Kept(ctx)
	if err != nil {
		return err
	}
	for _, raw := range parts {
		var x looked
		if json.Unmarshal(raw, &x) != nil || x.From < 0 || x.From+len(x.Fixed) > len(f.units) {
			continue
		}
		for i, s := range x.Fixed {
			u := &f.units[x.From+i]
			u.fixed, u.done = s, true
			f.good = f.good || u.text != ""
		}
		f.notes = append(f.notes, x.Notes...)
	}
	return nil
}

func (f *fixer) add(row int, s string) {
	for _, part := range chop(s, unitLetters, 0) {
		if core := strings.TrimSpace(part); core != "" {
			lead, trail, _ := strings.Cut(part, core)
			f.units = append(f.units, unit{row: row, lead: lead, text: core, trail: trail, fixed: core})
		} else {
			f.units = append(f.units, unit{row: row, lead: part})
		}
	}
}

// rows puts the units together again.
func (f *fixer) rows(old []string) []string {
	out := make([]string, len(old))
	for _, u := range f.units {
		out[u.row] += u.lead + u.fixed + u.trail
	}
	return out
}

func (f *fixer) all(progress func(float64)) error {
	var words []string
	open := 0
	for _, u := range f.units {
		words = append(words, u.text)
		if !u.done {
			open++
		}
	}
	f.said = plainWords(strings.Join(words, " "))
	if f.heard && open > 0 && len(f.units) >= topicLines {
		if err := f.about(strings.Join(words, "\n")); err != nil {
			return err
		}
	}
	size, err := f.bytesFor(strings.Join(words, "\n"), min(f.room()*2/5, f.MaxTokens*2/3)) // an answer may have to name every line
	if err != nil {
		return err
	}
	for from := 0; from < len(f.units); {
		if f.units[from].done {
			from++
			continue
		}
		to, bytes := from, 0
		for to < len(f.units) && !f.units[to].done && to-from < partLines && (to == from || bytes+len(f.units[to].text) <= size) {
			bytes += len(f.units[to].text)
			to++
		}
		notes, lost := len(f.notes), f.lost
		f.lost = nil
		if err := f.part(from, to); err != nil {
			return err
		}
		if f.lost == nil { // a stretch with a lost line is looked at again by the next try
			f.lost = lost
			x := looked{From: from, Notes: f.notes[notes:]}
			for _, u := range f.units[from:to] {
				x.Fixed = append(x.Fixed, u.fixed)
			}
			if err := f.keep(x); err != nil {
				return err
			}
		}
		if from = to; progress != nil {
			progress(float64(from) / float64(len(f.units)))
		}
	}
	if !f.good && f.lost != nil {
		return f.lost
	}
	slices.SortStableFunc(f.notes, func(a, b note) int { return a.Row - b.Row })
	return nil
}

// part asks about some lines. When the answer cannot be used it asks about each half, and in the end leaves the line as it is.
func (f *fixer) part(from, to int) error {
	if !slices.ContainsFunc(f.units[from:to], func(u unit) bool { return u.text != "" }) {
		return nil
	}
	answer, err := f.say(f.question(from, to))
	var got struct {
		Changes []struct {
			Line  int    `json:"line"`
			Wrong string `json:"wrong"`
			Right string `json:"right"`
		} `json:"changes"`
	}
	if err == nil && json.Unmarshal([]byte(answer), &got) != nil {
		err = flow.Fail("answer_odd")
	}
	if bad := (*flow.Failure)(nil); errors.As(err, &bad) && slices.Contains([]string{"answer_odd", "answer_cut", "answer_empty", "too_long"}, bad.Code) {
		if to-from > 1 {
			half := (from + to) / 2
			if err := f.part(from, half); err != nil {
				return err
			}
			return f.part(half, to)
		}
		f.lost = bad
		f.notes = append(f.notes, note{f.units[from].row, f.units[from].text, "", lang.T("Chưa soát được")})
		return nil
	}
	if err != nil {
		return err
	}
	f.good = true
	for _, c := range got.Changes {
		i := from + c.Line - 1
		if c.Line < 1 || i >= to {
			continue
		}
		u := &f.units[i]
		text, ok := replaced(u.fixed, unnumbered(c.Wrong), unnumbered(c.Right))
		if !ok || text == u.fixed {
			continue
		}
		if why := f.refuse(u.text, text); why != "" {
			f.notes = append(f.notes, note{u.row, u.text, text, lang.T("Không sửa: %s", why)})
		} else {
			u.fixed = text
		}
	}
	for _, u := range f.units[from:to] {
		if u.fixed != u.text {
			f.notes = append(f.notes, note{u.row, u.text, u.fixed, lang.T("Đã sửa")})
		}
	}
	return nil
}

// about asks once what a recording is about. A model that knows it finds more of the words that were misheard. Without an answer the work goes on.
func (f *fixer) about(text string) error {
	size, err := f.bytesFor(text, f.room()/2)
	if err != nil {
		return err
	}
	if len(text) > size { // the beginning, the middle and the end
		part, half := size/3, (len(text)-size/3)/2
		text = cut(text, part) + "\n…\n" + cut(cutLeft(text, len(text)-half), part) + "\n…\n" + cutLeft(text, part)
	}
	t := *f.talk
	t.Schema, t.MaxTokens = nil, 400
	answer, err := t.say(question([]material{{name: lang.T("Lời đã chép"), text: text}}, lang.T(topicAsk)))
	if bad := (*flow.Failure)(nil); errors.As(err, &bad) && slices.Contains([]string{"answer_cut", "answer_empty", "too_long"}, bad.Code) {
		return nil
	}
	f.topic = cut(oneLine(answer), 1500)
	return err
}

func (f *fixer) question(from, to int) string {
	list := slices.Clone(f.words)
	if f.topic != "" {
		list = append(list, material{name: lang.T("Chủ đề và từ hay gặp, do máy đoán"), text: f.topic})
	}
	if from > 0 {
		var before []string
		for _, u := range f.units[max(0, from-contextRows):from] {
			before = append(before, cutLeft(u.fixed, 400))
		}
		list = append(list, material{name: lang.T("Đoạn ngay trước, chỉ để hiểu"), text: strings.Join(before, "\n")})
	}
	var b strings.Builder
	for i, u := range f.units[from:to] {
		fmt.Fprintf(&b, "%d| %s\n", i+1, u.text)
	}
	list = append(list, material{name: lang.T("Các dòng cần soát"), text: b.String()})
	var what []string
	for _, w := range f.what {
		what = append(what, lang.T(fixWords[w]))
	}
	ask := lang.T("Soát “Các dòng cần soát”. Số đứng trước dấu | là số của dòng. Chỉ sửa: %s.", strings.Join(what, "; "))
	if f.extra != "" {
		ask += "\n" + lang.T("Dặn thêm: %s", f.extra)
	}
	return question(list, ask)
}

func cutLeft(s string, most int) string {
	if len(s) <= most {
		return s
	}
	s = s[len(s)-most:]
	for s != "" && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

// refuse says why a correction is not taken. A model that follows words in the text instead of its task ends here too.
func (f *fixer) refuse(before, after string) string {
	if f.numbers && !slices.Equal(numbersIn(before), numbersIn(after)) {
		return lang.T("đổi con số")
	}
	if !slices.Equal(denialsIn(before), denialsIn(after)) {
		return lang.T("đổi ý có và không")
	}
	a, b := []rune(strings.Join(grounding.Words(before), " ")), []rune(strings.Join(grounding.Words(after), " "))
	onlyLooks := !slices.ContainsFunc(f.what, func(w string) bool { return w != "signs" && w != "capitals" })
	if onlyLooks && string(a) != string(b) {
		return lang.T("đổi cả chữ")
	}
	// One word of a short line may always change, but never most of the line.
	if most := max(int(f.most*float64(len(a))), min(4, len(a)/2)); len(b) == 0 || distance(a, b) > most || len([]rune(after)) > len([]rune(before))*3/2+10 {
		return lang.T("đổi quá nhiều")
	}
	if f.heard {
		return f.refuseHeard(before, after)
	}
	return ""
}

// countWords are the words that make numbers; "không" and "linh" also mean other things and are left out. The second one is how it is compared.
var countWords = map[string]string{"một": "một", "mốt": "một", "hai": "hai", "ba": "ba", "bốn": "bốn", "tư": "bốn", "năm": "năm", "lăm": "lăm", "sáu": "sáu", "bảy": "bảy", "bẩy": "bảy", "tám": "tám", "chín": "chín",
	"mười": "mười", "mươi": "mươi", "chục": "chục", "trăm": "trăm", "nghìn": "nghìn", "ngàn": "nghìn", "triệu": "triệu", "tỷ": "tỷ", "tỉ": "tỷ", "rưỡi": "rưỡi"}

var englishCounts = strings.Fields("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty thirty forty fifty sixty seventy eighty ninety hundred thousand million billion half")

// numbersIn returns the numbers of a line in their order, as they are written, and the words for numbers.
func numbersIn(s string) (out []string) {
	for _, w := range strings.Fields(folded(s)) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '%' && r != '-' })
		if strings.ContainsFunc(w, unicode.IsDigit) {
			out = append(out, w)
		} else if n := countWords[w]; n != "" {
			out = append(out, n)
		} else if lang.IsEnglish() && slices.Contains(englishCounts, w) {
			out = append(out, w)
		}
	}
	return out
}

// distance is the number of letters that were added, taken away or changed.
func distance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		last := row[0]
		row[0] = i + 1
		for j := range b {
			cost := last
			if a[i] != b[j] {
				cost++
			}
			last = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
