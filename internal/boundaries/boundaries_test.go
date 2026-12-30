// Package boundaries fails the build when a package reaches around the modules that guard Wails, the network and the person's files.
package boundaries

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Who may import what. Paths are relative to the repository.
var imports = map[string][]string{
	"github.com/wailsapp/wails": {"internal/platform"},
	"net/http":                  {"internal/netgate", "internal/engines"}, // engines only reaches this machine; its own test holds it to that
	"net":                       {"internal/netgate", "internal/engines"},
	"crypto/tls":                {"internal/netgate"},
}

// Who may open files by path. try-engine and make-update are tools for developers and not part of the app.
// platform reads the package of an update that the app fetched and checked, to hand it to the desktop library.
// speech unpacks the files of a model, in the process of the engine, which has no database and no network.
// pdf only opens what the printing program left in a folder that pdf made for it.
var openers = []string{"cmd/try-engine", "cmd/make-update", "internal/platform", "internal/downloads", "internal/files", "internal/storage", "internal/logging", "internal/pdf", "internal/speech"}
var opening = []string{"Open", "OpenFile", "Create", "CreateTemp", "ReadFile", "WriteFile", "OpenRoot", "OpenInRoot", "Remove", "RemoveAll", "Rename", "DirFS", "CopyFS", "ReadDir", "Symlink", "Link", "Truncate"}

func problems(name, dir string, src any) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	osName := ""
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if p == "os" {
			osName = "os"
			if im.Name != nil {
				osName = im.Name.Name
			}
		}
		for guarded, allowed := range imports {
			if (p == guarded || strings.HasPrefix(p, guarded+"/")) && !(guarded == "net" && p != "net") && !slices.Contains(allowed, dir) {
				out = append(out, dir+" imports "+p)
			}
		}
	}
	if osName != "" && !slices.Contains(openers, dir) {
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok && x.Name == osName && slices.Contains(opening, s.Sel.Name) {
					out = append(out, dir+" calls os."+s.Sel.Name)
				}
			}
			return true
		})
	}
	return out, nil
}

func TestBoundaries(t *testing.T) {
	seen := 0
	for _, top := range []string{"internal", "cmd"} {
		root := filepath.Join("..", "..", top)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			seen++
			dir := filepath.ToSlash(strings.TrimPrefix(filepath.Dir(path), filepath.Join("..", "..")+string(filepath.Separator)))
			found, err := problems(path, dir, nil)
			for _, p := range found {
				t.Error(p)
			}
			return err
		})
		if err != nil && !(top == "cmd" && strings.Contains(err.Error(), "no such file")) {
			t.Fatal(err)
		}
	}
	if seen < 5 {
		t.Fatalf("only %d files were looked at", seen)
	}
}

func TestViolationsAreFound(t *testing.T) {
	src := `package x
import ("net/http"; "github.com/wailsapp/wails/v3/pkg/application"; o "os")
var _ = http.Get
var _ = application.New
var _, _ = o.ReadFile("x")`
	found, err := problems("x.go", "internal/x", src)
	if err != nil || len(found) != 3 {
		t.Fatal(found, err)
	}
}
