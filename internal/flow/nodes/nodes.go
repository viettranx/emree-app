// Package nodes holds the kinds of nodes. Their ids and Vietnamese names are the ones of the approved catalogue.
package nodes

import (
	"context"
	"errors"

	"localai/internal/fashion"
	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/media"
	"localai/internal/parsers"
	"localai/internal/pdf"
	"localai/internal/speech"
	"localai/internal/workflows/transcribe"
	"localai/internal/workflows/translate"
)

// Basic returns the nodes that need nothing but what is wired into them, in the order of the palette.
func Basic() []flow.Definition {
	return []flow.Definition{inText(), inNumber(), inBool(), inChoice(), outShow(), textTemplate(), textJoin(), textChanges(), flowIf(), flowCheck(), flowList(), flowItem(), flowValue()}
}

// Reader reads files. A parsers.Worker does it in a process of its own.
type Reader interface {
	Plain(ctx context.Context, f parsers.Format, file []byte) (string, error)
	Sheets(ctx context.Context, file []byte) ([]parsers.Sheet, error)
}

// WithFiles returns the nodes that take files or make them.
func WithFiles(r Reader) []flow.Definition {
	return []flow.Definition{inFile(), inFiles(), docRead(r), docWrite(), tableRead(r), tableWrite()}
}

// Tables returns the nodes that turn tables into other tables.
func Tables() []flow.Definition {
	return []flow.Definition{tableClean(), tableFilter(), tableSort(), tableColumns(), tableCompute(), tableGroup(), tablePivot(), tableJoin(), tableAppend(), tableRows(), tableFromList(), tableSetColumn()}
}

// Listener writes down the recording at a path.
type Listener interface {
	Listen(ctx context.Context, path string, o transcribe.Options) error
}

// WithSound returns the nodes that take recordings, and those that work with what was said in them.
func WithSound(l Listener) []flow.Definition {
	return []flow.Definition{inMedia(), audioText(l), subsMake()}
}

// WithModels returns the nodes that ask a chat model.
func WithModels(source llm.Source) []flow.Definition {
	return []flow.Definition{aiAsk(source), aiExtract(source), aiFix(source)}
}

// Translator translates with the checks of the translation page.
type Translator interface {
	TranslatePiece(ctx context.Context, p translate.Piece, on func(float64)) (translate.PieceResult, error)
}

// WithTranslation returns the node that translates.
func WithTranslation(t Translator) []flow.Definition {
	return []flow.Definition{docTranslate(t)}
}

func num(n float64) *float64 { return &n }

func out(id string, v flow.Value) map[string]flow.Value { return map[string]flow.Value{id: v} }

// bad points at a setting that does not suit the others.
func bad(setting string) *flow.Failure {
	return flow.Fail("setting_invalid", "setting", setting)
}

// options makes choices from pairs of an id and a title.
func options(pairs ...string) (list []flow.Option) {
	for i := 0; i+1 < len(pairs); i += 2 {
		list = append(list, flow.Option{ID: pairs[i], Title: pairs[i+1]})
	}
	return list
}

func toggle(id, title string, on bool) flow.Setting {
	return flow.Setting{ID: id, Title: title, Control: flow.CtlToggle, Default: on}
}

func advanced(list ...flow.Setting) []flow.Setting {
	for i := range list {
		list[i].Advanced = true
	}
	return list
}

func one(id, title string, kinds ...flow.Kind) []flow.Port {
	return []flow.Port{{ID: id, Title: title, Kinds: kinds}}
}

// told gives the errors of the packages that do the work their words. Only a stopped engine is worth another try.
func told(err error) error {
	if p := (*parsers.Error)(nil); errors.As(err, &p) {
		return flow.Fail(p.Code)
	}
	if f := (*flow.Failure)(nil); errors.As(err, &f) {
		return f
	}
	for _, k := range []struct {
		err  error
		code string
	}{
		{llm.ErrNoModel, "no_model"}, {llm.ErrNoEngine, "no_engine"}, {llm.ErrNoMemory, "no_memory"}, {llm.ErrTooLong, "too_long"},
		{translate.ErrEmpty, "text_empty"}, {translate.ErrSameLanguage, "language_same"},
		{pdf.ErrNoPrinter, "no_printer"}, {pdf.ErrFailed, "pdf_failed"}, {media.ErrFormat, "sound_unreadable"}, {media.ErrNoDecoder, "sound_no_decoder"}, {media.ErrLong, "sound_too_long"}, {transcribe.ErrOption, "words_many"},
		{fashion.ErrRefused, "picture_refused"}, {fashion.ErrNoWriter, "no_model"}, {fashion.ErrNoTranslator, "no_model"}, {fashion.ErrWish, "picture_words"},
	} {
		if errors.Is(err, k.err) {
			return flow.Fail(k.code)
		}
	}
	if s := (*speech.Error)(nil); errors.As(err, &s) {
		switch s.Code {
		case speech.CodeMemory:
			return flow.Fail("no_memory")
		case speech.CodeSound:
			return flow.Fail("sound_unreadable")
		case speech.CodeLanguage:
			return flow.Fail("sound_language")
		case speech.CodeMissing:
			return flow.Fail("no_engine")
		}
		return &flow.Failure{Code: "engine"}
	}
	if errors.Is(err, llm.ErrEngine) {
		return &flow.Failure{Code: "engine"}
	}
	return err
}
