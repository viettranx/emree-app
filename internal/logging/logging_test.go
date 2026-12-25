package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContentIsHidden(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l.Info("run.started", ID("run", "R4ND0M-1"), Num("bytes", 12), ID("file", "hop-dong.pdf"), ID("text", "xin chào anh"), ID("path", "/Users/an/x"))
	l.Info("Nội dung lạ")
	_ = l.Close()
	b, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"hop-dong", "xin", "Users", "Nội"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("%q is in the log", bad)
		}
	}
	if !strings.Contains(string(b), `"run":"R4ND0M-1","bytes":12`) {
		t.Errorf("useful fields are missing: %s", b)
	}
}

func TestOldLogsAreDropped(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l.out.max = 300
	for i := range 40 {
		l.Info("tick", Num("n", int64(i)))
	}
	_ = l.Close()
	items, _ := os.ReadDir(dir)
	b, _ := os.ReadFile(filepath.Join(dir, fileName))
	if len(items) != keep+1 || !strings.Contains(string(b), `"n":39`) {
		t.Fatal(len(items), string(b))
	}
}
