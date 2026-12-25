package nodes

import (
	"context"
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"localai/internal/fashion"
	"localai/internal/files"
	"localai/internal/flow"
	"localai/internal/lang"
)

// Painter makes pictures and clips on the graphics card. What it gets are JPEGs from a PhotoReader, and what it returns are JPEGs, or an MP4 for Move.
type Painter interface {
	NewPicture(ctx context.Context, words, shape string) ([]byte, error)
	ChangePicture(ctx context.Context, words string, photos [][]byte) ([]byte, error)
	Dress(ctx context.Context, face, outfit, place []byte, spot, note string) ([]byte, error)
	Move(ctx context.Context, first []byte, motion, words string) ([]byte, error)
}

// PhotoReader opens a picture of the person apart from the app, and returns it as a clean JPEG.
type PhotoReader interface {
	Picture(ctx context.Context, file []byte) ([]byte, error)
}

// What the nodes need, by the names of the models for each kind of work.
const (
	needDress = "fashion"
	needMake  = "image_gen"
	needEdit  = "image_edit"
)

// WithPictures returns the nodes that take pictures, and those that make pictures and clips.
func WithPictures(p Painter, r PhotoReader) []flow.Definition {
	return []flow.Definition{inImage(), inImages(), imageNew(p), imageEdit(p, r), imageDress(p, r), videoNew(p, r)}
}

func onlyImage() []flow.Kind { return []flow.Kind{flow.Image} }

func takePicture(c *flow.Call, raw json.RawMessage) (flow.Value, error) {
	v, err := takeFile(c, raw, extensions["picture"])
	v.Kind = flow.Image
	return v, err
}

func inImage() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.image", Icon: "image", Title: "Ảnh", About: "Một ảnh đưa vào khi chạy",
			Outputs:  []flow.Output{{ID: "i", Title: "Ảnh", Kind: flow.Image}},
			Settings: named("Ảnh", largest())}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			if none(c.Form) {
				return nil, missing(c)
			}
			v, err := takePicture(c, c.Form)
			return out("i", v), err
		},
	}
}

func inImages() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.images", Icon: "images", Title: "Nhiều ảnh", About: "Vài ảnh đưa vào cùng lúc",
			Outputs: []flow.Output{{ID: "i", Title: "Các ảnh", Kind: flow.Image, List: true}},
			Settings: named("Các ảnh",
				flow.Setting{ID: "max", Title: "Tối đa", Advanced: true, Control: flow.CtlNumber, Default: 20, Min: num(1), Max: num(mostFiles), Whole: true, Unit: "ảnh"},
				largest())}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			list, err := takeMany(c, func(raw json.RawMessage) (flow.Value, error) { return takePicture(c, raw) })
			return out("i", list), err
		},
	}
}

// takeMany takes a list of chosen files.
func takeMany(c *flow.Call, take func(raw json.RawMessage) (flow.Value, error)) (flow.Value, error) {
	var raws []json.RawMessage
	if !none(c.Form) && json.Unmarshal(c.Form, &raws) != nil {
		return flow.Value{}, wrong(c)
	}
	if len(raws) == 0 {
		if err := missing(c); err != nil {
			return flow.Value{}, err
		}
	}
	if most := int(c.Settings.Number("max")); len(raws) > most {
		return flow.Value{}, flow.Fail("files_many", "max", strconv.Itoa(most))
	}
	list := flow.ListValue()
	list.Items = []flow.Value{}
	for _, raw := range raws {
		v, err := take(raw)
		if err != nil {
			return flow.Value{}, err
		}
		list.Items = append(list.Items, v)
	}
	return list, nil
}

// photo is a picture that came through a wire. b is nil when nothing did.
type photo struct {
	flow.FileRef
	b []byte
}

func opened(ctx context.Context, c *flow.Call, r PhotoReader, port string) (p photo, err error) {
	v, ok := c.In[port]
	if !ok {
		return p, nil
	}
	var b []byte
	if p.FileRef, b, err = c.Open(v); err != nil {
		return p, err
	}
	p.b, err = r.Picture(ctx, b)
	return p, told(err)
}

// keptAs stores what was made under the name of the picture it was made of.
func keptAs(c *flow.Call, port string, kind flow.Kind, name string, b []byte, mark bool) (map[string]flow.Value, error) {
	ext := map[flow.Kind]string{flow.Image: ".jpg", flow.Video: ".mp4"}[kind]
	v, err := c.SaveAs(kind, strings.TrimSuffix(name, path.Ext(name))+ext, b, mark)
	return out(port, v), err
}

func imageNew(p Painter) flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "image.new", Version: 1, Group: "img", Icon: "image-plus", Title: "Vẽ ảnh", About: "Ảnh từ lời mô tả", Words: []string{"tạo ảnh", "minh hoạ"},
			Outputs: []flow.Output{{ID: "i", Title: "Ảnh", Kind: flow.Image}},
			Settings: []flow.Setting{
				{ID: "words", Title: "Ảnh cần có gì", Hint: "Chữ trên ảnh dễ sai dấu, bạn nên thêm chữ sau", Control: flow.CtlPrompt, Required: true, Portable: true, Max: num(1000)},
				{ID: "shape", Title: "Khung ảnh", Control: flow.CtlSegmented, Default: "square", Portable: true, Options: options("square", "Vuông", "tall", "Dọc", "wide", "Ngang")},
			},
			Can: flow.Can{Pictures: needMake}},
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			words := filled(c, "words")
			if strings.TrimSpace(words) == "" {
				return nil, flow.Fail("text_empty")
			}
			b, err := p.NewPicture(fashion.For(ctx, c.Place()), words, c.Settings.Text("shape"))
			if err != nil {
				return nil, told(err)
			}
			return keptAs(c, "i", flow.Image, files.ShortName(words, lang.T("Ảnh"))+".", b, false)
		},
	}
}

func imageEdit(p Painter, r PhotoReader) flow.Definition {
	more := []string{"i2", "i3"}
	return flow.Definition{
		Manifest: flow.Manifest{Type: "image.edit", Version: 1, Group: "img", Icon: "wand-sparkles", Title: "Ghép và sửa ảnh", About: "Sửa ảnh theo lời dặn, hoặc ghép tới 3 ảnh", Words: []string{"đổi nền", "xoá vật"},
			Inputs:  []flow.Port{{ID: "i", Title: "Ảnh", Kinds: onlyImage()}, {ID: more[0], Title: "Ảnh thứ hai", Kinds: onlyImage(), Optional: true}, {ID: more[1], Title: "Ảnh thứ ba", Kinds: onlyImage(), Optional: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Ảnh", Kind: flow.Image}},
			Settings: []flow.Setting{
				{ID: "words", Title: "Cần sửa gì", Hint: "Phần không nhắc tới sẽ được giữ nguyên", Control: flow.CtlPrompt, Required: true, Portable: true, Max: num(1000)},
			},
			Can: flow.Can{Pictures: needEdit}},
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			words := filled(c, "words")
			if strings.TrimSpace(words) == "" {
				return nil, flow.Fail("text_empty")
			}
			first, err := opened(ctx, c, r, "i")
			if err != nil {
				return nil, err
			}
			list, mark := [][]byte{first.b}, first.Mark
			for _, port := range more {
				one, err := opened(ctx, c, r, port)
				if err != nil {
					return nil, err
				}
				if one.b != nil {
					list, mark = append(list, one.b), mark || one.Mark
				}
			}
			b, err := p.ChangePicture(fashion.For(ctx, c.Place()), words, list)
			if err != nil {
				return nil, told(err)
			}
			return keptAs(c, "o", flow.Image, first.Name, b, mark)
		},
	}
}

func imageDress(p Painter, r PhotoReader) flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "image.dress", Version: 1, Group: "img", Icon: "shirt", Title: "Mặc đồ cho người mẫu", About: "Ảnh người mẫu mặc bộ đồ của shop", Words: []string{"phối đồ", "thời trang", "thử đồ"},
			Inputs:  []flow.Port{{ID: "p", Title: "Người mẫu", Kinds: onlyImage(), Optional: true}, {ID: "s", Title: "Bộ đồ", Kinds: onlyImage()}, {ID: "b", Title: "Nơi chụp", Kinds: onlyImage(), Optional: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Ảnh", Kind: flow.Image}},
			Settings: []flow.Setting{
				{ID: "spot", Title: "Nơi chụp có sẵn", Hint: "Dùng khi chưa đưa ảnh nơi chụp vào. Không đưa ảnh người mẫu thì dùng Mai, người mẫu có sẵn của app", Control: flow.CtlSegmented, Default: "cafe", Options: options("cafe", "Quán cà phê", "park", "Công viên")},
				{ID: "note", Title: "Dặn thêm", Hint: "Ví dụ: áo bỏ ngoài quần, tay cầm túi", Control: flow.CtlText, Portable: true, Max: num(200)},
			},
			Can: flow.Can{Pictures: needDress}},
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			var got [3]photo
			for i, port := range []string{"p", "s", "b"} {
				var err error
				if got[i], err = opened(ctx, c, r, port); err != nil {
					return nil, err
				}
			}
			b, err := p.Dress(fashion.For(ctx, c.Place()), got[0].b, got[1].b, got[2].b, c.Settings.Text("spot"), c.Settings.Text("note"))
			if err != nil {
				return nil, told(err)
			}
			return keptAs(c, "o", flow.Image, got[1].Name, b, true)
		},
	}
}

func videoNew(p Painter, r PhotoReader) flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "video.new", Version: 1, Group: "vid", Icon: "clapperboard", Title: "Quay clip ngắn", About: "Clip gần 4 giây, khung dọc, không tiếng, từ ảnh có người", Words: []string{"video", "phim"},
			Inputs:  one("i", "Ảnh đầu", flow.Image),
			Outputs: []flow.Output{{ID: "v", Title: "Clip", Kind: flow.Video}},
			Settings: []flow.Setting{
				{ID: "motion", Title: "Người trong ảnh làm gì", Control: flow.CtlSelect, Default: "stand", Options: options("stand", "Đứng tự nhiên, chỉnh lại áo", "turn", "Xoay nhẹ người", "own", "Theo lời dặn của tôi")},
				{ID: "words", Title: "Động tác", Hint: "Ví dụ: đưa tay vuốt tóc rồi nhìn sang phải", Control: flow.CtlText, Required: true, Portable: true, Max: num(200), ShowIf: map[string]string{"motion": "own"}},
			},
			Can: flow.Can{Pictures: needDress}},
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			first, err := opened(ctx, c, r, "i")
			if err != nil {
				return nil, err
			}
			b, err := p.Move(fashion.For(ctx, c.Place()), first.b, c.Settings.Text("motion"), c.Settings.Text("words"))
			if err != nil {
				return nil, told(err)
			}
			return keptAs(c, "v", flow.Video, first.Name, b, false) // the words are in the clip already
		},
	}
}
