// Package pdf turns web pages and documents into PDF files with what the computer already has. Nothing is fetched while it does so.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"

	"localai/internal/parsers"
)

const (
	longest = time.Minute
	most    = 50 << 20 // bytes of a page that comes in or goes out
)

var (
	ErrNoPrinter = errors.New("no program that can make a PDF") // Linux without a browser of the Chromium family
	ErrFailed    = errors.New("the PDF could not be made")
)

// Maker makes PDF files. Its worker reads documents apart from the app.
type Maker struct{ Worker *parsers.Worker }

// PDF returns a file as a PDF. The file is untrusted: programs, frames and everything from elsewhere are taken out.
func (m Maker) PDF(ctx context.Context, name string, file []byte) ([]byte, error) {
	format, err := parsers.ReadableFormat(name)
	if err != nil {
		return nil, err
	}
	switch format {
	case parsers.HTML:
		text, _, err := parsers.Decode(file)
		if err != nil {
			return nil, err
		}
		return printed(ctx, []byte(text), false)
	case parsers.DOCX, parsers.MD, parsers.TXT:
		// Reading it first also refuses damaged and locked files and zip bombs.
		text, err := m.Worker.Plain(ctx, format, file)
		if err != nil {
			return nil, err
		}
		if format == parsers.DOCX {
			if page, err := fromWord(ctx, file); err == nil {
				return printed(ctx, page, true)
			}
		}
		return printed(ctx, pageOf(text, format == parsers.TXT), true)
	}
	return nil, &parsers.Error{Code: parsers.CodeFormat}
}

func printed(ctx context.Context, page []byte, dress bool) ([]byte, error) {
	safe, err := clean(page, dress)
	if err != nil {
		return nil, err
	}
	limited, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	out, err := print(limited, safe)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, ErrNoPrinter):
		return nil, err
	case err != nil:
		return nil, errors.Join(ErrFailed, err)
	case !bytes.HasPrefix(out, []byte("%PDF-")) || len(out) > most:
		return nil, ErrFailed
	}
	return out, nil
}

func run(cmd *exec.Cmd, in []byte) error {
	_, err := output(cmd, in)
	return err
}

func output(cmd *exec.Cmd, in []byte) ([]byte, error) {
	cmd.Stdin = bytes.NewReader(in)
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	return cmd.Output()
}
