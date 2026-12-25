package engines

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"localai/internal/llm"
)

func TestComfyStaysOnThisMachine(t *testing.T) {
	args := strings.Join(comfyArguments(ComfyLaunch{Python: "/p", Home: "/h", Work: "/w"}, 9), " ")
	for _, want := range []string{"--listen 127.0.0.1", "--port 9", "--offline", "--disable-all-custom-nodes", "--disable-metadata", "--input-directory " + filepath.FromSlash("/w/input")} {
		if !strings.Contains(args, want) {
			t.Error(want, "is missing in", args)
		}
	}
}

func TestStagesOfAPicture(t *testing.T) {
	graph := map[string]any{"8": map[string]any{"class_type": "MiniMaxH3ImageConditioning"}, "9": map[string]any{"class_type": "KSampler"}, "10": map[string]any{"class_type": "VAEDecode"}}
	now := PictureStep{Stage: StageLoad}
	var got []Stage
	send := func(text string) (bool, error) {
		return follow([]byte(text), "p", graph, &now, func(s PictureStep) { got = append(got, s.Stage) })
	}
	for _, text := range []string{
		`{"type":"status","data":{}}`,
		`{"type":"executing","data":{"node":"8","prompt_id":"other"}}`,
		`{"type":"executing","data":{"node":"8","prompt_id":"p"}}`,
		`{"type":"executing","data":{"node":"9","prompt_id":"p"}}`,
		`{"type":"progress","data":{"node":"9","prompt_id":"p","value":2,"max":6}}`,
	} {
		if done, err := send(text); done || err != nil {
			t.Fatal(text, done, err)
		}
	}
	if now.Step != 2 || now.Of != 6 {
		t.Fatal(now)
	}
	_, _ = send(`{"type":"executing","data":{"node":"10","prompt_id":"p"}}`)
	if want := []Stage{StageRead, StageDraw, StageFinish}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if done, err := send(`{"type":"execution_success","data":{"prompt_id":"p"}}`); !done || err != nil {
		t.Fatal(done, err)
	}
	if _, err := send(`{"type":"execution_error","data":{"prompt_id":"p","exception_type":"torch.OutOfMemoryError"}}`); !errors.Is(err, llm.ErrNoMemory) {
		t.Fatal(err)
	}
}
