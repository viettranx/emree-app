// Package ocr reads the words in pictures with a model made for that, on systems that bring no text recognition of their own.
package ocr

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"localai/internal/llm"
	"localai/internal/parsers"
)

const (
	// spotting is the task of PaddleOCR-VL that gives every line of text with its four corners.
	spotting = "Spotting:"
	longest  = 8000 // tokens; a full page of A4 takes less than half
)

// With returns a reader that asks the model of the source. The model is loaded when the first picture comes and may stay for the next one.
func With(source func() llm.Source) parsers.See {
	return func(ctx context.Context, jpeg []byte) ([]parsers.Seen, error) {
		m, release, err := source().Use(ctx, llm.Read)
		if errors.Is(err, llm.ErrNoModel) || errors.Is(err, llm.ErrNoEngine) {
			return nil, &parsers.Error{Code: parsers.CodeScanned}
		}
		if err != nil {
			return nil, err
		}
		defer release()
		a, err := m.Generate(ctx, llm.Request{Messages: []llm.Message{{Role: "user", Content: spotting, Pictures: [][]byte{jpeg}}}, MaxTokens: longest}, nil)
		if err != nil {
			return nil, err
		}
		if a.Stop == llm.StopLength {
			return nil, nil // it went round in circles, and half a page must not pass for a whole one
		}
		return lines(a.Text), nil
	}
}

var (
	placed  = regexp.MustCompile(`([^\n]*?)((?:<\|LOC_\d{1,4}\|>){8})`)
	number  = regexp.MustCompile(`\d+`)
	sign    = regexp.MustCompile(`<\|[^|\n]*\|>|</?s>`)
	formula = regexp.MustCompile(`\\\((.*?)\\\)`)
	power   = regexp.MustCompile(`\s*\^\s*\{?\s*([23])\s*\}?`)
	plain   = strings.NewReplacer(`\times`, "×", `\%`, "%", `\,`, "", `\cdot`, "·", `\mathrm`, "", `\text`, "", "^", "", "{", "", "}", "")
)

// lines reads the answer. The model says each place in thousandths of the picture.
func lines(answer string) []parsers.Seen {
	var out []parsers.Seen
	for _, m := range placed.FindAllStringSubmatch(answer, -1) {
		s := parsers.Seen{Text: strings.TrimSpace(formula.ReplaceAllStringFunc(sign.ReplaceAllString(m[1], ""), unit))}
		if s.Text == "" {
			continue
		}
		for i, n := range number.FindAllString(m[2], 8) {
			v, _ := strconv.Atoi(n) // at most four digits
			s.Corners[i/2][i%2] = float64(min(v, 1000)) / 1000
		}
		out = append(out, s)
	}
	return out
}

// unit writes what the model took for a formula as people do: "\( m^{2} \)" is m².
func unit(s string) string {
	s = strings.TrimSuffix(strings.TrimPrefix(s, `\(`), `\)`)
	s = power.ReplaceAllStringFunc(s, func(p string) string {
		if strings.Contains(p, "2") {
			return "²"
		}
		return "³"
	})
	return strings.TrimSpace(plain.Replace(s))
}
