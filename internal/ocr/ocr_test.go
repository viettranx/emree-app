package ocr

import (
	"context"
	"errors"
	"testing"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/parsers"
)

type none struct{ err error }

func (n none) Use(context.Context, llm.Role) (llm.Model, func(), error) { return nil, nil, n.err }

func TestReadsTheAnswerOfTheModel(t *testing.T) {
	m := &llmtest.Model{Size: 16 << 10, Reply: func(r llm.Request) (string, error) {
		if len(r.Messages) != 1 || len(r.Messages[0].Pictures) != 1 {
			t.Error("one picture is asked about at a time")
		}
		return "Diện tích 40 \\( m^{2} \\)<|LOC_60|><|LOC_218|><|LOC_386|><|LOC_218|><|LOC_386|><|LOC_239|><|LOC_60|><|LOC_239|>\n<|LOC_1|><|LOC_1|><|LOC_1|><|LOC_1|><|LOC_1|><|LOC_1|><|LOC_1|><|LOC_1|>\nno place</s>", nil
	}}
	got, err := With(func() llm.Source { return m })(t.Context(), []byte("jpeg"))
	if err != nil || len(got) != 1 || got[0].Text != "Diện tích 40 m²" || got[0].Corners != [4][2]float64{{.06, .218}, {.386, .218}, {.386, .239}, {.06, .239}} {
		t.Fatal(got, err)
	}
	if len(m.Roles) != 1 || m.Roles[0] != llm.Read {
		t.Fatal(m.Roles)
	}
}

func TestSaysWhenNothingCanRead(t *testing.T) {
	for from, want := range map[error]error{llm.ErrNoModel: &parsers.Error{Code: parsers.CodeScanned}, llm.ErrNoMemory: llm.ErrNoMemory} {
		if _, err := With(func() llm.Source { return none{from} })(t.Context(), nil); !errors.Is(err, want) {
			t.Error(from, "gave", err)
		}
	}
}
