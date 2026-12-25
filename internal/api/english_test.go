package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"localai/internal/bots"
	"localai/internal/downloads"
	"localai/internal/files"
	"localai/internal/flow"
	"localai/internal/lang"
)

// native are Vietnamese words that stay in English too.
var native = regexp.MustCompile(`đồng|\d đ|chị|tôi|bạn`)

var marks = regexp.MustCompile(`(?i)[ăâđêôơưàáảãạằắẳẵặầấẩẫậèéẻẽẹềếểễệìíỉĩịòóỏõọồốổỗộờớởỡợùúủũụừứửữựỳýỷỹỵ]`)

func useEnglish(t *testing.T) {
	t.Helper()
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
}

// allEnglish fails for each text in v that is still Vietnamese. The words a step is found by may be both.
func allEnglish(t *testing.T, name string, v any) {
	t.Helper()
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(v); err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(b.Bytes(), &tree); err != nil {
		t.Fatal(err)
	}
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch v := v.(type) {
		case string:
			if marks.MatchString(native.ReplaceAllString(v, "")) {
				t.Errorf("%s is not English: %q", at, v)
			}
		case []any:
			for i, x := range v {
				walk(fmt.Sprintf("%s.%d", at, i), x)
			}
		case map[string]any:
			for k, x := range v {
				if k != "words" || !strings.HasPrefix(at, "step") {
					walk(at+"."+k, x)
				}
			}
		}
	}
	walk(name, tree)
}

func TestEverythingHandedOutIsEnglish(t *testing.T) {
	c, _, base := start(t)
	useEnglish(t)
	for _, m := range c.nodes.Manifests() {
		allEnglish(t, "step "+m.Type, m)
	}
	list, err := c.flows.List(t.Context())
	if err != nil || len(list) < 18 {
		t.Fatal(len(list), err)
	}
	allEnglish(t, "list", list)
	for _, i := range list {
		w, err := c.flows.Get(t.Context(), i.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		allEnglish(t, i.ID, w)
		if _, problems := c.nodes.Check(w); len(problems) > 0 {
			t.Errorf("%s cannot run in English: %+v", i.ID, problems)
		}
	}
	templates, err := c.bots.Templates(t.Context())
	if err != nil || len(templates) == 0 {
		t.Fatal(err)
	}
	allEnglish(t, "templates", templates)
	library, err := c.reports.Templates(t.Context())
	if err != nil || len(library.Areas) == 0 {
		t.Fatal(err)
	}
	allEnglish(t, "reports", library)
	for _, k := range known {
		allEnglish(t, "error", failure(k.err))
	}
	for _, err := range []error{errors.New("x"), &downloads.SpaceError{Need: 12_500_000_000, Free: 1_000_000_000}} {
		allEnglish(t, "error", failure(err))
	}
	work := filepath.Join(base, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := c.files.Allow(t.Context(), work, files.ReadWrite); err != nil {
		t.Fatal(err)
	}
	for _, access := range []bots.Access{bots.Read, bots.Write} {
		b, err := c.bots.Get(t.Context(), bots.BuiltIn)
		if err != nil {
			t.Fatal(err)
		}
		b.Access = access
		who, err := c.who(t.Context(), b)
		if err != nil || !who.Tools.HasFolders() {
			t.Fatal(err)
		}
		allEnglish(t, "prompt", who.System)
		allEnglish(t, "tools", who.Tools.List())
	}
	if left := lang.Missing(); len(left) > 0 {
		t.Errorf("without English: %q", left)
	}
}

func TestAnErrorInEnglish(t *testing.T) {
	useEnglish(t)
	if f := failure(&downloads.SpaceError{Need: 12_500_000_000, Free: 1_000_000_000}); f.Message != "There isn't enough disk space: 12.5 GB is needed, 1.0 GB is free." {
		t.Error(f.Message)
	}
	if f := failure(fmt.Errorf("wrapped: %w", bots.ErrNoBot)); f.Message != "This assistant is no longer available." {
		t.Error(f.Message)
	}
	if f := failure(flow.Fail("table_many_rows")); f.Code != "table_many_rows" {
		t.Error(f)
	}
}

func TestTheLanguageChangesAtOnce(t *testing.T) {
	c, _, _ := start(t)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
	told := ""
	c.OnLanguage = func() { told += lang.Code() + lang.T("Thoát") }
	name := func() string {
		b, err := c.bots.Get(t.Context(), bots.BuiltIn)
		if err != nil {
			t.Fatal(err)
		}
		return b.Name + ", " + b.About
	}
	if name() != "Trợ lý, Giúp việc chung" {
		t.Error(name())
	}
	for _, code := range []string{"en", "vi"} {
		if err := c.settings.Set(t.Context(), "app.language", json.RawMessage(`"`+code+`"`)); err != nil {
			t.Fatal(err)
		}
		if code == "en" && name() != "Assistant, Everyday help" {
			t.Error(name())
		}
	}
	if told != "enQuitviThoát" || name() != "Trợ lý, Giúp việc chung" {
		t.Error(told, name())
	}
}

func TestACopyKeepsItsLanguage(t *testing.T) {
	c, _, _ := start(t)
	useEnglish(t)
	mine, err := c.flows.Copy(t.Context(), "meeting-minutes", "")
	if err != nil || mine.Name != "Meeting minutes" {
		t.Fatal(mine, err)
	}
	lang.Set(lang.Vietnamese)
	if mine, err = c.flows.Get(t.Context(), mine.ID, 0); err != nil || mine.Name != "Meeting minutes" || mine.Nodes[0].Title != "Recording or video" {
		t.Errorf("a copy changed its language: %+v %v", mine, err)
	}
	if one, err := c.flows.Get(t.Context(), "meeting-minutes", 0); err != nil || one.Name != "Biên bản cuộc họp" {
		t.Error(one.Name, err)
	}
	if mine, err = c.flows.Restore(t.Context(), mine.ID); err != nil || mine.Name != "Meeting minutes" || mine.Nodes[0].Title != "Ghi âm hoặc video" {
		t.Errorf("the original has to come back in the language of the app: %+v %v", mine, err)
	}
}
