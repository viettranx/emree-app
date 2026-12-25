package boundaries

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The licences we may ship. Anything else, also an unknown one, needs a decision first.
var shippable = regexp.MustCompile(`^(MIT|ISC|BSD-2-Clause|BSD-3-Clause|Apache-2\.0)\b`)
var copyleft = regexp.MustCompile(`(?i)GPL|unknown`)

// licenceRows reads the tables: name to version and licence.
func licenceRows(doc string) map[string][2]string {
	rows := map[string][2]string{}
	for _, line := range strings.Split(doc, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) == 6 && !strings.HasPrefix(cells[1], "--") {
			rows[strings.TrimSpace(cells[1])] = [2]string{strings.TrimSpace(cells[2]), strings.TrimSpace(cells[3])}
		}
	}
	delete(rows, "Module")
	delete(rows, "Package")
	return rows
}

// missing compares dependencies (name to version, an empty version is not compared) with the rows.
func missing(deps map[string]string, rows map[string][2]string) []string {
	var out []string
	for name, version := range deps {
		if row, ok := rows[name]; !ok || (version != "" && row[0] != version) {
			out = append(out, name+" "+version)
		}
	}
	return out
}

func TestEveryDependencyHasALicence(t *testing.T) {
	root := filepath.Join("..", "..")
	doc, err := os.ReadFile(filepath.Join(root, "docs", "licences.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := licenceRows(string(doc))
	for name, row := range rows {
		if !shippable.MatchString(row[1]) || copyleft.MatchString(row[1]) {
			t.Errorf("%s has the licence %q", name, row[1])
		}
	}

	deps := map[string]string{}
	for system, cgo := range map[string]string{"darwin": "1", "windows": "0", "linux": "1"} {
		cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}", "./cmd/localai")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOOS="+system, "CGO_ENABLED="+cgo)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(system, err, stderr.String())
		}
		for _, line := range strings.Split(string(out), "\n") {
			if name, version, ok := strings.Cut(line, " "); ok {
				deps[name] = version
			}
		}
	}
	if len(deps) < 5 {
		t.Fatalf("only %d modules were found", len(deps))
	}
	raw, err := os.ReadFile(filepath.Join(root, "frontend", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var page struct{ Dependencies map[string]string }
	if err := json.Unmarshal(raw, &page); err != nil || len(page.Dependencies) == 0 {
		t.Fatal("frontend/package.json has no dependencies", err)
	}
	for name := range page.Dependencies {
		deps[name] = "" // a range such as ^19.3.1, not a version
	}
	for _, m := range missing(deps, rows) {
		t.Errorf("%s has no row in docs/licences.md; read its licence file and add one", m)
	}
}

func TestAMissingLicenceIsFound(t *testing.T) {
	rows := licenceRows("| Module | Version | Licence | Source |\n|---|---|---|---|\n| a | v1 | MIT | x |\n| b | v1 | MIT | x |\n")
	if got := missing(map[string]string{"a": "v1", "b": "v2", "c": ""}, rows); len(rows) != 2 || len(got) != 2 {
		t.Fatal(rows, got)
	}
}
