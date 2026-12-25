package media

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJoinPutsClipsOneAfterTheOther(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no FFmpeg here")
	}
	dir := t.TempDir()
	one, list, to := filepath.Join(dir, "a.mp4"), filepath.Join(dir, "list.txt"), filepath.Join(dir, "to.mp4")
	if b, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1:r=24", "-c:v", "mpeg4", one).CombinedOutput(); err != nil {
		t.Skip("this FFmpeg cannot make the sample:", string(b))
	}
	join := func(text string) error {
		if err := os.WriteFile(list, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return Join(t.Context(), ffmpeg, list, to)
	}
	if err := join("file a.mp4\nfile a.mp4\n"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(one)
	after, err := os.Stat(to)
	if err != nil || after.Size() < before.Size()+before.Size()/4 {
		t.Fatal("the second clip is missing:", before.Size(), after, err)
	}
	if join("file "+one+"\n") == nil {
		t.Fatal("a list may name files elsewhere")
	}
}
