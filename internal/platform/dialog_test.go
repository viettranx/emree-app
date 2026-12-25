package platform

import (
	"errors"
	"testing"
)

func TestAClosedDialogIsAnEmptyChoice(t *testing.T) {
	if paths, err := unlessCancelled([]string(nil), errors.New("cancelled by user")); paths != nil || err != nil {
		t.Error(paths, err)
	}
	if path, err := unlessCancelled("a.docx", nil); path != "a.docx" || err != nil {
		t.Error(path, err)
	}
	if _, err := unlessCancelled("", errors.New("no such window")); err == nil {
		t.Error("a real failure was hidden")
	}
}
