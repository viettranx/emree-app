package nodes

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/speech"
	"localai/internal/workflows/transcribe"
)

// recordings are the endings that the decoder of the system or FFmpeg may know.
var recordings = []string{".mp3", ".m4a", ".wav", ".aac", ".ogg", ".flac", ".aiff", ".mp4", ".mov", ".m4v", ".mkv", ".webm"}

func inMedia() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.media", Icon: "file-audio", Title: "Ghi âm hoặc video", About: "Tệp có tiếng người nói",
			Outputs: []flow.Output{{ID: "f", Title: "Tệp", Kind: flow.File}},
			Settings: named("Ghi âm hoặc video",
				flow.Setting{ID: "max_mb", Title: "Dung lượng tối đa", Advanced: true, Control: flow.CtlNumber, Default: flow.MaxMedia >> 20, Min: num(1), Max: num(flow.MaxMedia >> 20), Whole: true, Unit: "MB"})}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			if none(c.Form) {
				return nil, missing(c)
			}
			v, err := takeFile(c, c.Form, recordings)
			return out("f", v), err
		},
	}
}

// ownWords is an input for names and terms: one on each line, or with commas between them.
func ownWords() flow.Port {
	return flow.Port{ID: "w", Title: "Từ riêng", Kinds: []flow.Kind{flow.Text}, Optional: true}
}

func wordsOf(c *flow.Call) ([]string, error) {
	list, err := transcribe.Words(slices.Concat(c.Settings.Rows("words"), strings.FieldsFunc(c.In["w"].Text(), func(r rune) bool { return strings.ContainsRune("\n,;", r) })))
	return list, told(err)
}

// stretch is a finished part of a recording, up to Done.
type stretch struct {
	Done  time.Duration `json:"done"`
	Total time.Duration `json:"total"`
	Lines []flow.Said   `json:"lines"`
}

// heardBefore puts in the lines of an earlier try and says how far it came.
func heardBefore(ctx context.Context, c *flow.Call, s *flow.Script) (from time.Duration, err error) {
	parts, err := c.Kept(ctx)
	if err != nil {
		return 0, err
	}
	for _, raw := range parts {
		var x stretch
		if err := json.Unmarshal(raw, &x); err != nil {
			return 0, err
		}
		from, s.Lines = x.Done, append(s.Lines, x.Lines...)
		if c.Progress != nil && x.Total > 0 {
			c.Progress(float64(x.Done) / float64(x.Total))
		}
	}
	return from, nil
}

func audioText(l Listener) flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "audio.text", Version: 1, Group: "audio", Icon: "captions", Title: "Chép lời", About: "Tiếng nói thành chữ", Words: []string{"gỡ băng", "biên bản"},
			Inputs:  append(one("a", "Ghi âm hoặc video", flow.File), ownWords()),
			Outputs: []flow.Output{{ID: "t", Title: "Bản chép lời", Kind: flow.Transcript}},
			Settings: append([]flow.Setting{
				modelSetting(),
				{ID: "language", Title: "Ngôn ngữ", Control: flow.CtlSelect, Default: "vi", English: guess, Options: options("vi", "Tiếng Việt", guess, "Tự nhận biết", "en", "Tiếng Anh", "zh", "Tiếng Trung", "ja", "Tiếng Nhật", "ko", "Tiếng Hàn")},
				{ID: "words", Title: "Từ riêng nên nghe đúng", Hint: "Đưa nhiều từ vào lúc nghe có thể làm máy bỏ sót lời. Nên để tên riêng ở bước Soát lại chữ", Control: flow.CtlRows, Max: num(100)},
			}, advanced(flow.Setting{ID: "silence", Title: "Bỏ câu máy tự thêm lúc im lặng", Hint: "Như “cảm ơn các bạn đã theo dõi” khi không ai nói gì", Control: flow.CtlToggle, Default: true})...),
			Can: flow.Can{Role: string(llm.Speech), Heavy: true}},
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			words, err := wordsOf(c)
			if err != nil {
				return nil, err
			}
			_, path, done, err := c.Path(c.In["a"])
			if err != nil {
				return nil, err
			}
			defer done()
			s := flow.Script{Language: c.Settings.Text("language")}
			if s.Language == guess {
				s.Language = ""
			}
			from, err := heardBefore(ctx, c, &s)
			if err != nil {
				return nil, err
			}
			err = l.Listen(llm.Prefer(ctx, c.Settings.Text("model")), path, transcribe.Options{
				Options: speech.Options{Language: s.Language, Words: words},
				From:    from,
				OnProgress: func(p transcribe.Progress) error {
					before := len(s.Lines)
					for _, x := range p.Lines {
						if text := oneLine(x.Text); text != "" && !(x.Doubt == transcribe.Phantom && c.Settings.On("silence")) {
							from := x.Start.Milliseconds()
							if n := len(s.Lines); n > 0 {
								from = max(from, s.Lines[n-1].Start)
							}
							s.Lines = append(s.Lines, flow.Said{Start: from, End: max(from, x.End.Milliseconds()), Text: text, Doubt: string(x.Doubt)})
						}
					}
					if c.Progress != nil && p.Total > 0 {
						c.Progress(float64(p.Done) / float64(p.Total))
					}
					return c.Keep(ctx, stretch{p.Done, p.Total, s.Lines[before:]})
				},
			})
			if err != nil {
				return nil, told(err)
			}
			if len(s.Lines) == 0 { // another model may hear something
				if err := c.DropKept(ctx); err != nil {
					return nil, err
				}
				return nil, flow.Fail("speech_none")
			}
			v, ok := flow.ScriptValue(s)
			if !ok {
				return nil, flow.Fail("value_too_big")
			}
			return out("t", v), nil
		},
	}
}

// Takes says what the person may choose for an input node: the endings, whether several, and the most bytes of one. pictures says whether this computer can read them. ok is false for a node that takes no file.
func Takes(kind string, s flow.Settings, pictures bool) (endings []string, many bool, most int64, ok bool) {
	kind, _, _ = strings.Cut(kind, "@")
	switch kind {
	case "in.media":
		endings = recordings
	case "in.image", "in.images":
		endings = extensions["picture"]
	case "in.file", "in.files":
		types := s.Rows("types")
		for _, t := range types {
			if t == "picture" && len(types) > 1 && !pictures {
				continue // this computer cannot read them, so they are not offered
			}
			endings = append(endings, extensions[t]...)
		}
	default:
		return nil, false, 0, false
	}
	return endings, kind == "in.files" || kind == "in.images", int64(s.Number("max_mb")) << 20, true
}

func over(most float64) error { return flow.Fail("file_over", "max", strconv.Itoa(int(most))) }
