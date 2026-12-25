package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDroppedFilesReachTheChatByToken(t *testing.T) {
	base, d := t.TempDir(), &heard{desktop: desktop{quit: make(chan struct{})}}
	c := New(filepath.Join(base, "LocalAI"))
	c.System = d
	c.Open(t.Context())
	defer c.Close()
	s := NewChatService(c)
	var paths []string
	for _, name := range []string{"báo giá.md", "ghi chú.txt", "phim.mp4"} {
		path := filepath.Join(base, name)
		if err := os.WriteFile(path, []byte("Tổng cộng 45 triệu"), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	if r := s.TakeFile(t.Context(), paths[0]); r.OK {
		t.Error("a path of the page was opened")
	}
	c.Dropped("chat", paths)
	data := d.data.(map[string]any)
	files := data["files"].([]DroppedFile)
	if d.name != "file.dropped" || data["part"] != "chat" || len(files) != 3 {
		t.Fatalf("%s %v", d.name, data)
	}
	for i, want := range []bool{true, true, false} {
		r := s.TakeFile(t.Context(), files[i].Token)
		if r.OK != want || want && (r.Data.Name != filepath.Base(paths[i]) || r.Data.Path != paths[i]) {
			t.Errorf("%s: %+v", files[i].Name, r)
		}
	}
	if r := s.TakeFile(t.Context(), files[0].Token); r.OK {
		t.Error("a token works once")
	}
}
