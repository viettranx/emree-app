package nodes

import (
	"context"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"localai/internal/flow"
)

const mostFiles = 200

// extensions are the files that some node can read, by the choices of the person.
var extensions = map[string][]string{"word": {".docx"}, "pdf": {".pdf"}, "excel": {".xlsx", ".xlsm"}, "csv": {".csv", ".tsv"}, "web": {".html", ".htm"}, "text": {".txt", ".md", ".markdown"}, "picture": {".jpg", ".jpeg", ".png", ".webp"}}

func fileTypes(def ...string) flow.Setting {
	return flow.Setting{ID: "types", Title: "Nhận loại tệp", Control: flow.CtlMulti, Default: def, Required: true,
		Options: options("word", "Word", "pdf", "PDF", "excel", "Excel", "csv", "CSV", "text", "Tệp chữ", "web", "Trang web (HTML)", "picture", "Ảnh chụp giấy tờ")}
}

func largest() flow.Setting {
	return flow.Setting{ID: "max_mb", Title: "Dung lượng tối đa", Advanced: true, Control: flow.CtlNumber, Default: flow.MaxFile >> 20, Min: num(1), Max: num(flow.MaxFile >> 20), Whole: true, Unit: "MB"}
}

// takeFile checks a chosen file against the settings of the node.
func takeFile(c *flow.Call, raw json.RawMessage, endings []string) (flow.Value, error) {
	v, err := c.Chosen(raw)
	if err != nil {
		return v, err
	}
	var f flow.FileRef
	if err := v.Into(&f); err != nil {
		return v, err
	}
	ext := strings.ToLower(path.Ext(f.Name))
	if !slices.Contains(endings, ext) {
		return v, flow.Fail("file_kind")
	}
	if most := c.Settings.Number("max_mb"); float64(f.Size) > most*(1<<20) {
		return v, over(most)
	}
	return v, nil
}

func missing(c *flow.Call) error {
	if c.Settings.On("required") {
		return flow.Fail("form_missing", "port", c.Settings.Text("name"))
	}
	return nil
}

func inFile() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.file", Icon: "file-up", Title: "Chọn tệp", About: "Một tệp đưa vào khi chạy",
			Outputs:  []flow.Output{{ID: "f", Title: "Tệp", Kind: flow.File}},
			Settings: named("Tệp", fileTypes("word", "pdf", "excel", "csv"), largest())}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			if none(c.Form) {
				return nil, missing(c)
			}
			endings, _, _, _ := Takes("in.file", c.Settings, true)
			v, err := takeFile(c, c.Form, endings)
			return out("f", v), err
		},
	}
}

func inFiles() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.files", Icon: "files", Title: "Nhiều tệp", About: "Vài tệp đưa vào cùng lúc",
			Outputs: []flow.Output{{ID: "f", Title: "Các tệp", Kind: flow.File, List: true}},
			Settings: named("Các tệp", fileTypes("word", "pdf"),
				flow.Setting{ID: "max", Title: "Tối đa", Advanced: true, Control: flow.CtlNumber, Default: 20, Min: num(1), Max: num(mostFiles), Whole: true, Unit: "tệp"},
				largest())}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			endings, _, _, _ := Takes("in.files", c.Settings, true)
			list, err := takeMany(c, func(raw json.RawMessage) (flow.Value, error) { return takeFile(c, raw, endings) })
			return out("f", list), err
		},
	}
}
