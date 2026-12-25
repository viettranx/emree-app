package translate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"localai/internal/llm"
	"localai/internal/parsers"
)

func TestPiece(t *testing.T) {
	s := start(t, func(r llm.Request) (string, error) {
		if strings.Contains(asked(r), "12") {
			return "Bản dịch của đoạn có số mười ba là 13", nil // never the right number
		}
		return good(r)
	})
	ctx := context.Background()
	p := Piece{Text: "Hello there\n\nPay 12 dollars\n\nHello there again", Mode: parsers.Translated, Source: "en", Target: "vi"}
	last := 0.0
	r, err := s.TranslatePiece(ctx, p, func(f float64) { last = f })
	if want := "Bản dịch của đoạn: Hello there\n\n[chưa dịch] Pay 12 dollars\n\nBản dịch của đoạn: Hello there again"; err != nil || r.Text != want || r.Total != 3 || r.Failed != 1 || last != 1 {
		t.Fatalf("%+v %v %v", r, last, err)
	}
	p.Terms = []Term{{Source: "there", Target: "đằng kia"}}
	p.Text = "Hello there"
	if r, err = s.TranslatePiece(ctx, p, nil); err != nil || r.Failed != 1 {
		t.Errorf("a word that was not used was accepted: %+v %v", r, err)
	}
	p.Terms, p.Mode = nil, parsers.Bilingual
	p.File, p.Format = []byte("# Hello there\n"), parsers.MD
	if r, err = s.TranslatePiece(ctx, p, nil); err != nil || !strings.Contains(string(r.File), "# Hello there") || !strings.Contains(string(r.File), "Bản dịch của đoạn") {
		t.Errorf("%q %v", r.File, err)
	}
	p.File, p.Text, p.Source = nil, "Xin chào các bạn, hôm nay chúng ta họp về kế hoạch.", ""
	if _, err = s.TranslatePiece(ctx, p, nil); !errors.Is(err, ErrSameLanguage) {
		t.Error(err)
	}
	var runs, kept int
	_ = s.store.DB.QueryRow(`SELECT (SELECT count(*) FROM run), (SELECT count(*) FROM step_cache)`).Scan(&runs, &kept)
	if runs != 0 || kept != 0 {
		t.Error(runs, "runs and", kept, "texts were written down")
	}
}

func TestPieceGoesOnWhereItWas(t *testing.T) {
	broken := errors.New("the engine is gone")
	limit := 2
	s := start(t, nil)
	s.model.Reply = func(r llm.Request) (string, error) {
		if limit--; limit < 0 {
			return "", broken
		}
		return good(r)
	}
	kept := map[string]json.RawMessage{}
	p := Piece{Text: "Hello there\n\nHow are you\n\nSee you soon", Mode: parsers.Translated, Source: "en", Target: "vi", Keep: func(k string, done json.RawMessage) error { kept[k] = done; return nil }}
	if _, err := s.TranslatePiece(t.Context(), p, nil); !errors.Is(err, broken) || len(kept) != 2 {
		t.Fatal(err, kept)
	}
	limit, p.Known, s.model.Asked = 1, kept, nil
	r, err := s.TranslatePiece(t.Context(), p, nil)
	if want := "Bản dịch của đoạn: Hello there\n\nBản dịch của đoạn: How are you\n\nBản dịch của đoạn: See you soon"; err != nil || r.Text != want || len(s.model.Asked) != 1 {
		t.Fatal(r, err, len(s.model.Asked))
	}
	// Another language, or a damaged part, is asked again.
	for k := range kept {
		kept[k] = json.RawMessage(`{"Pieces":[]}`)
	}
	limit, s.model.Asked = 10, nil
	if r, err := s.TranslatePiece(t.Context(), p, nil); err != nil || r.Failed != 0 || len(s.model.Asked) != 3 {
		t.Error(r, err, len(s.model.Asked))
	}
}
