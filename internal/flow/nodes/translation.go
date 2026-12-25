package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"

	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/parsers"
	"localai/internal/workflows/translate"
)

func modelSetting() flow.Setting {
	return flow.Setting{ID: "model", Title: "Mô hình", Hint: "Để trống thì tự động", Control: flow.CtlModel}
}

// translated is a finished part of a translation.
type translated struct {
	Key  string          `json:"key"`
	Done json.RawMessage `json:"done"`
}

func docTranslate(t Translator) flow.Definition {
	languages := []string{"vi", "Tiếng Việt", "en", "Tiếng Anh", "zh", "Tiếng Trung", "ja", "Tiếng Nhật", "ko", "Tiếng Hàn"}
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "doc.translate", Icon: "languages", Title: "Dịch", About: "Dịch chữ, tệp hoặc bản chép lời",
			Inputs:  []flow.Port{{ID: "t", Title: "Chữ hoặc tệp", Kinds: []flow.Kind{flow.Text, flow.File, flow.Transcript}}},
			Outputs: []flow.Output{{ID: "o", Title: "Bản dịch", SameAs: "t"}},
			Settings: append([]flow.Setting{
				modelSetting(),
				{ID: "target", Title: "Dịch sang", Control: flow.CtlSelect, Default: "vi", English: "en", Portable: true, Options: options(languages...)},
				{ID: "look", Title: "Cách trình bày bản dịch", Control: flow.CtlSelect, Default: string(parsers.Translated), Options: options(string(parsers.Translated), "Chỉ bản dịch", string(parsers.Bilingual), "Song ngữ, dưới từng đoạn")},
				{ID: "terms", Title: "Từ riêng phải dịch đúng", Hint: "Dùng thêm cùng bảng từ của trang Dịch", Control: flow.CtlPairs},
			}, advanced(flow.Setting{ID: "source", Title: "Dịch từ", Control: flow.CtlSelect, Default: guess, Options: options(append([]string{guess, "Tự nhận biết"}, languages...)...)})...),
			Can: flow.Can{Role: string(llm.Translate), Heavy: true}}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			in := c.In["t"]
			p := translate.Piece{Mode: parsers.Mode(c.Settings.Text("look")), Target: c.Settings.Text("target"), Source: c.Settings.Text("source")}
			if p.Source == guess {
				p.Source = ""
			}
			for _, x := range c.Settings.Pairs("terms") {
				if to := oneLine(x.To); to != "" {
					p.Terms = append(p.Terms, translate.Term{Source: oneLine(x.From), Target: to})
				}
			}
			script, timed := in.Script()
			if timed { // an empty line between them, or short ones are taken for one paragraph
				p.Mode = parsers.Translated
				p.Text = strings.ReplaceAll(in.Text(), "\n", "\n\n")
			}
			var f flow.FileRef
			if in.Kind == flow.File {
				var err error
				if f, p.File, err = c.Open(in); err != nil {
					return nil, err
				}
				if p.Format, err = parsers.FormatOf(f.Name); err != nil {
					return nil, told(err)
				}
				if p.File == nil {
					p.File = []byte{}
				}
			} else if !timed {
				p.Text = in.Text()
			}
			if p.File == nil && strings.TrimSpace(p.Text) == "" {
				return out("o", in), nil
			}
			parts, err := c.Kept(ctx)
			if err != nil {
				return nil, err
			}
			p.Known = map[string]json.RawMessage{}
			for _, raw := range parts {
				var x translated
				if json.Unmarshal(raw, &x) == nil {
					p.Known[x.Key] = x.Done
				}
			}
			p.Keep = func(key string, done json.RawMessage) error { return c.Keep(ctx, translated{key, done}) }
			r, err := t.TranslatePiece(llm.Prefer(ctx, c.Settings.Text("model")), p, c.Progress)
			if errors.Is(err, translate.ErrSameLanguage) && p.Source == "" { // one of many may be in the wanted language already
				return out("o", in), nil
			}
			if err != nil {
				return nil, told(err)
			}
			if r.Total > 0 && r.Failed == r.Total {
				return nil, flow.Fail("not_translated")
			}
			if timed {
				return sameTimes(script, r.Text, p.Target)
			}
			if in.Kind == flow.Text {
				return out("o", flow.TextValue(r.Text)), nil
			}
			ext := path.Ext(f.Name)
			return saved(c, "o", strings.TrimSuffix(f.Name, ext)+" ("+p.Target+")", ext, r.File)
		},
		Verify: func(s flow.Settings, wired func(string) bool) []*flow.Failure {
			if !wired("target") && s.Text("source") == s.Text("target") {
				return []*flow.Failure{bad("source")}
			}
			return nil
		},
	}
}

// sameTimes puts translated lines in the place of the spoken ones. Every line keeps its time, so there must be as many as before.
func sameTimes(s flow.Script, text, language string) (map[string]flow.Value, error) {
	rows := strings.Split(text, "\n\n")
	if len(rows) != len(s.Lines) {
		return nil, flow.Fail("not_translated")
	}
	for i, r := range rows {
		s.Lines[i].Text, s.Lines[i].Heard = oneLine(r), ""
	}
	s.Language = language
	v, ok := flow.ScriptValue(s)
	if !ok {
		return nil, flow.Fail("not_translated")
	}
	return out("o", v), nil
}
