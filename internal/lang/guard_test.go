package lang_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"localai/catalogue"
	"localai/internal/lang"
)

// later are the packages that do not speak English yet, and a tool for developers. Take a line out to have it checked.
var later = []string{"cmd/try-engine/"}

// words are files with Vietnamese that the app looks for or writes on purpose, whatever its own language is.
var words = map[string]string{
	"internal/lang/lang.go":                           "the letters of Vietnamese",
	"internal/grounding/":                             "number words and dates in texts of the person",
	"internal/parsers/cell_kinds.go":                  "ways to write money in a cell",
	"internal/parsers/fold.go":                        "letters without their marks",
	"internal/settings/keys.go":                       "the name of a voice",
	"internal/speak/split.go":                         "numbers and dates in a text that is read aloud",
	"internal/workflows/transcribe/transcribe.go":     "sentences a model makes up in silence",
	"internal/workflows/translate/dates.go":           "dates in the texts and in the language they are put into",
	"internal/workflows/translate/language.go":        "how a language is recognized",
	"internal/workflows/translate/number_words.go":    "number words in texts",
	"internal/workflows/translate/numbers.go":         "numbers in texts",
	"internal/flow/nodes/model_fix.go: countWords":    "number words in what was said",
	"internal/flow/nodes/model_fix_guard.go: denials": "words that turn the meaning of a sentence around",
	"internal/flow/nodes/table_join.go: sure":         "marks inside a key that nobody sees",
	"internal/flow/nodes/table_join.go: letters":      "one letter that has no mark to take off",
	"internal/flow/assist/names.go: plain":            "one letter that has no mark to take off",
	"internal/parsers/xlsx_sums.go: isTotal":          "names of rows with totals",
	"internal/report/correct.go: isTotal":             "names of rows with totals",
	"internal/report/currency.go: dongs":              "ways to write money",
	"internal/report/describe.go: measureOf":          "the unit of money",
	"internal/report/checks.go: monthName":            "English has names for the months",
	"internal/report/example.go: exampleStaff":        "names of people",
	"internal/report/look.go: spanName":               "English has names for the months",
	"internal/report/format.go: IsMoney":              "ways to write money",
	"internal/report/format.go: Full":                 "the unit of money",
	"internal/report/format.go: unitWord":             "the unit of money",
	"internal/report/general.go: measure":             "the unit of money",
	"internal/report/render.go: firms":                "how names of companies begin",
	"internal/report/render.go: table":                "the unit of money",
	"internal/report/render.go: value":                "the unit of money",
	"internal/report/sheet.go: unknown":               "what a model wrote for nothing, in either language",
	"internal/report/standout.go: largestDebts":       "the unit of money",
	"internal/report/tones.go: toneWords":             "states in the files of the person",
	"internal/report/words.go: told":                  "the unit of money",
	"internal/reports/assistant.go: claims":           "what a model says in Vietnamese",
	"internal/speak/desk.go: Sample":                  "voices read Vietnamese",
	"internal/workflows/chat/evidence.go: sourceName": "a heading in either language",
	"internal/workflows/chat/web.go: searched":        "what a model says in Vietnamese",
	"internal/workflows/chat/web.go: wantsWeb":        "what a person asks in Vietnamese",
	"internal/workflows/chat/web.go: wantsPage":       "what a person asks in Vietnamese",
}

// tables are texts that stand on their own and are looked up where they are used. The value says where.
var tables = map[string]string{
	"internal/agent/look.go: onlyData":                    "read, search",
	"internal/agent/web.go: aboutWeb":                     "Prompt",
	"internal/agent/web.go: onlyWeb":                      "webSearch, webRead",
	"internal/api/result.go: known":                       "failure",
	"internal/api/services.go: homeNames":                 "place",
	"internal/bots/bots.go: builtIn":                      "scan, Reset",
	"internal/bots/prompt.go: noFolders":                  "Parts",
	"internal/bots/prompt.go: place":                      "Parts",
	"internal/bots/prompt.go: placeWithWeb":               "Parts",
	"internal/bots/prompt.go: rules":                      "Parts",
	"internal/bots/prompt.go: titles":                     "Prompt",
	"internal/files/access.go: oldFolder":                 "Replace",
	"internal/lang/style.go: weekdays":                    "Weekday",
	"internal/flow/assist/assistant.go: failure":          "its last line",
	"internal/flow/assist/prompt.go: done":                "its last lines",
	"internal/flow/assist/prompt.go: goOn":                "opening",
	"internal/flow/assist/prompt.go: rules":               "opening",
	"internal/flow/assist/prompt.go: templates":           "opening",
	"internal/flow/assist/values.go: forms":               "form",
	"internal/flow/assist/values.go: onlyPerson":          "read",
	"internal/flow/failure.go: kindNames":                 "Kind.Name",
	"internal/flow/failure.go: messages":                  "Failure.Message",
	"internal/flow/nodes/files.go: fileTypes":             "options of a manifest",
	"internal/flow/nodes/model_ask.go: lengths":           "aiAsk",
	"internal/flow/nodes/model_ask.go: longAnswer":        "aiAsk",
	"internal/flow/nodes/model_ask.go: looks":             "aiAsk",
	"internal/flow/nodes/model_ask.go: mergeWords":        "aiAsk",
	"internal/flow/nodes/model_ask.go: onlyAsked":         "aiAsk",
	"internal/flow/nodes/model_ask.go: personas":          "aiAsk",
	"internal/flow/nodes/model_ask.go: tongues":           "aiAsk",
	"internal/flow/nodes/model_extract.go: extractSystem": "aiExtract",
	"internal/flow/nodes/model_extract.go: kindWords":     "fields",
	"internal/flow/nodes/model_extract.go: unknown":       "aiExtract",
	"internal/flow/nodes/model_fix.go: fixSystem":         "aiFix",
	"internal/flow/nodes/model_fix.go: fixWords":          "aiFix",
	"internal/flow/nodes/model_fix.go: topicAsk":          "aiFix",
	"internal/flow/nodes/report.go: reportData":           "options of its manifest",
	"internal/flow/nodes/translation.go: docTranslate":    "options of its manifest",
	"internal/flow/nodes/table_sums.go: madeNames":        "sumName",
	"internal/flow/nodes/table_sums.go: sumNames":         "sumName",
	"internal/knowledge/ask.go: rules":                    "Ask",
	"internal/llm/frame.go: OnlyData":                     "whoever puts a frame into a prompt",
	"internal/parsers/scan.go: scanNote":                  "joinPages, See, Scan",
	"internal/report/assign.go: notWhatItSays":            "its last line",
	"internal/report/checks.go: cancelledOrders":          "countOf",
	"internal/report/clean.go: clean":                     "left",
	"internal/report/clean.go: cleanChart":                "left",
	"internal/report/describe.go: families":               "metricsOf",
	"internal/report/example.go: exampleItems":            "ExampleOf",
	"internal/report/example.go: exampleRooms":            "ExampleOf",
	"internal/report/example.go: exampleCustomers":        "ExampleOf",
	"internal/report/example.go: exampleChannels":         "ExampleOf",
	"internal/report/example.go: exampleBranches":         "ExampleOf",
	"internal/report/example.go: exampleOf":               "ExampleOf",
	"internal/report/example.go: exampleSales":            "ExampleOf",
	"internal/report/example.go: exampleDebts":            "ExampleOf",
	"internal/report/example.go: exampleCash":             "ExampleOf",
	"internal/report/example.go: exampleTasks":            "ExampleOf",
	"internal/report/example.go: exampleAds":              "ExampleOf",
	"internal/report/example.go: exampleWork":             "ExampleOf",
	"internal/report/example.go: exampleMeeting":          "ExampleOf",
	"internal/report/groups.go: restFormat":               "group, restPrefix",
	"internal/report/period.go: Presets":                  "where they are shown",
	"internal/report/prepare.go: headerUnits":             "prepare",
	"internal/report/tables.go: items":                    "left",
	"internal/reports/assistant.go: assistantRole":        "talk",
	"internal/reports/assistant.go: list":                 "its loop",
	"internal/reports/guess.go: guessTask":                "guess",
	"internal/reports/library.go: areas":                  "Templates",
	"internal/reports/open.go: sampleFile":                "example",
	"internal/reports/remark.go: task":                    "write",
	"internal/reports/tell.go: formNames":                 "tellChange",
	"internal/reports/tell.go: grainNames":                "tellChange",
	"internal/speak/sound.go: noteAI":                     "where a file is saved",
	"internal/workflows/chat/compose.go: cutShort":        "compose",
	"internal/workflows/chat/compose.go: leftOut":         "compose",
	"internal/workflows/chat/evidence.go: keptWord":       "keep",
	"internal/workflows/chat/onward.go: goOnAfter":        "goOn",
	"internal/workflows/chat/onward.go: halfLine":         "goOn",
	"internal/workflows/chat/evidence.go: readMore":       "keep",
	"internal/workflows/dictate/dictate.go: nothing":      "asked, words",
	"internal/workflows/dictate/dictate.go: question":     "asked",
}

// helpers look their first text up, like the functions of package lang. A name counts for its package.
var helpers = map[string][]string{
	"internal/agent":       {"no", "refuse"},
	"internal/api":         {"New"}, // of package translate, which looks the mark up where it writes it
	"internal/flow/assist": {"no", "tool", "prop"},
	"internal/flow/nodes":  {"options", "toggle", "one", "many", "named"}, // parts of a manifest
	"internal/report":      {"refuse", "countOf", "own", "left", "unitWord"},
	"internal/reports":     {"refuse", "tool", "prop"},
}

type literal struct{ where, text string }

// literals finds the Vietnamese texts of a file that no function of package lang, no helper and no table gets.
// It returns those that are looked up too, because they need an English text.
func literals(path, dir string, f *ast.File) (lost, found []literal) {
	add := func(name, text string, looked bool) {
		l := literal{path + ": " + name, text}
		if looked {
			found = append(found, l)
		} else {
			lost = append(lost, l)
		}
	}
	var walk func(n ast.Node, name string, looked bool)
	walk = func(n ast.Node, name string, looked bool) {
		ast.Inspect(n, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.CallExpr:
				if !looked && looksUp(x, dir) {
					for _, a := range x.Args {
						walk(a, name, true)
					}
					return false
				}
			case *ast.CompositeLit:
				if !looked && isManifest(x) {
					walk(x, name, true)
					return false
				}
			}
			if e, ok := x.(ast.Expr); ok {
				if text, ok := joined(e); ok {
					if lang.IsVietnamese(text) {
						add(name, text, looked)
					}
					return false
				}
			}
			return true
		})
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			_, looked := tables[path+": "+d.Name.Name]
			walk(d, d.Name.Name, looked)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if v, ok := s.(*ast.ValueSpec); ok {
					name := v.Names[0].Name
					_, looked := tables[path+": "+name]
					for _, x := range v.Values {
						walk(x, name, looked)
					}
				}
			}
		}
	}
	return lost, found
}

// early finds a variable of the package that is made with package lang before anybody chose a language.
func early(f *ast.File) (name string) {
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		ast.Inspect(g, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				if s, ok := x.Fun.(*ast.SelectorExpr); ok {
					if p, ok := s.X.(*ast.Ident); ok && p.Name == "lang" {
						name = g.Specs[0].(*ast.ValueSpec).Names[0].Name
					}
				}
			}
			return true
		})
	}
	return name
}

// joined is the text of a literal, or of several put together with +: the compiler makes one text of them.
func joined(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING || e.Kind == token.CHAR {
			s, err := strconv.Unquote(e.Value)
			return s, err == nil
		}
	case *ast.ParenExpr:
		return joined(e.X)
	case *ast.BinaryExpr:
		a, ok := joined(e.X)
		b, too := joined(e.Y)
		return a + b, ok && too && e.Op == token.ADD
	}
	return "", false
}

func looksUp(c *ast.CallExpr, dir string) bool {
	switch f := c.Fun.(type) {
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok && x.Name == "lang" {
			return true
		}
		return slices.Contains(helpers[dir], f.Sel.Name)
	case *ast.Ident:
		return slices.Contains(helpers[dir], f.Name)
	}
	return false
}

// isManifest says whether c is a manifest or a part of one. The registry of flow gives them out in the language of the app.
func isManifest(c *ast.CompositeLit) bool {
	kind := c.Type
	if list, ok := kind.(*ast.ArrayType); ok {
		kind = list.Elt
	}
	s, ok := kind.(*ast.SelectorExpr)
	return ok && slices.Contains([]string{"Manifest", "Setting", "Port", "Output", "Option"}, s.Sel.Name)
}

// covers says whether a line of words is about a text.
func covers(line string, l literal) bool {
	return l.where == line || !strings.Contains(line, ": ") && strings.HasPrefix(l.where, line)
}

func covered(l literal) bool {
	for line := range words {
		if covers(line, l) {
			return true
		}
	}
	return false
}

func TestEveryVietnameseTextInTheCodeHasAnEnglishOne(t *testing.T) {
	root, texts := filepath.Join("..", ".."), lang.Texts()
	senses := map[string]bool{}
	for k := range texts {
		if _, word, ok := strings.Cut(k, "#"); ok {
			senses[word] = true
		}
	}
	var all []literal
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if slices.ContainsFunc(later, func(x string) bool { return strings.HasPrefix(rel, x) }) {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if err != nil {
				return err
			}
			if name := early(f); name != "" {
				t.Errorf("%s: %s is translated when the program starts, so it keeps that language", rel, name)
			}
			lost, found := literals(rel, filepath.ToSlash(filepath.Dir(rel)), f)
			all = append(append(all, lost...), found...)
			for _, l := range lost {
				if !covered(l) {
					t.Errorf("%s has a text that is not looked up: %q", l.where, l.text)
				}
			}
			for _, l := range found {
				if _, ok := texts[l.text]; !ok && !senses[l.text] && !covered(l) {
					t.Errorf("%s has a text without English: %q", l.where, l.text)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, list := range []map[string]string{words, tables} {
		for line := range list {
			if !slices.ContainsFunc(all, func(l literal) bool { return covers(line, l) }) {
				t.Errorf("%s is on a list and has no Vietnamese text", line)
			}
		}
	}
}

// The catalogue of models is not Go code, so the search above does not see the texts in it.
func TestTheLabelsOfTheCatalogueAreTranslated(t *testing.T) {
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
	for _, m := range regexp.MustCompile(`"label_vi": *"([^"]+)"`).FindAllStringSubmatch(string(catalogue.List), -1) {
		if lang.T(m[1]) == m[1] {
			t.Errorf("%q has no English", m[1])
		}
	}
}
