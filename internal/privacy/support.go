package privacy

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"regexp"
	"runtime"
	"strings"
	"time"

	"localai/internal/brand"
	"localai/internal/storage"
)

// About is the first file of a support file: versions and counts, nothing the person wrote.
type About struct {
	AppVersion    string           `json:"app_version"`
	OS            string           `json:"os"`
	Arch          string           `json:"arch"`
	SchemaVersion int              `json:"schema_version"`
	Counts        map[string]int64 `json:"counts"`
}

// Item is one file inside a support file.
type Item struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// SupportFile says where the file is, relative to the data folder, and what it holds.
type SupportFile struct {
	Path  string `json:"path"`
	About About  `json:"about"`
	Items []Item `json:"items"`
}

const hidden = "(hidden)"

var (
	codeShape  = regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*$`)
	valueShape = regexp.MustCompile(`^[A-Za-z0-9_:-]{1,64}$`)
)

// CreateSupportFile writes the file into the data folder. The app never sends it anywhere.
func CreateSupportFile(ctx context.Context, s *storage.Store, now time.Time) (SupportFile, error) {
	about, err := describe(ctx, s)
	if err != nil {
		return SupportFile{}, err
	}
	words, err := privateWords(ctx, s)
	if err != nil {
		return SupportFile{}, err
	}
	root, err := s.Root()
	if err != nil {
		return SupportFile{}, err
	}
	defer root.Close()
	if err := root.MkdirAll("support", 0o700); err != nil {
		return SupportFile{}, err
	}
	out := SupportFile{Path: "support/support-" + now.UTC().Format("20060102-150405") + ".zip", About: about}
	f, err := root.OpenFile(out.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return SupportFile{}, err
	}
	out.Items, err = fill(f, root, about, words)
	if err = errors.Join(err, f.Close()); err != nil {
		return SupportFile{}, errors.Join(err, root.Remove(out.Path))
	}
	return out, nil
}

func fill(f io.Writer, root *os.Root, about About, words []string) ([]Item, error) {
	z := zip.NewWriter(f)
	first, err := json.MarshalIndent(about, "", "  ")
	if err != nil {
		return nil, err
	}
	w, err := z.Create("about.json")
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(first); err != nil {
		return nil, err
	}
	items := []Item{{"about.json", int64(len(first))}}
	// The names are fixed, so a file that someone else put in the folder is not taken along.
	for _, name := range []string{"app.log", "app.log.1", "app.log.2", "app.log.3", "app.log.4"} {
		st, err := root.Lstat("logs/" + name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() {
			continue
		}
		w, err := z.Create(name)
		if err != nil {
			return nil, err
		}
		n, err := copyLog(w, root, "logs/"+name, words)
		if err != nil {
			return nil, err
		}
		items = append(items, Item{name, n})
	}
	return items, z.Close()
}

func copyLog(w io.Writer, root *os.Root, name string, words []string) (int64, error) {
	r, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	total := int64(0)
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		n, err := w.Write(append(cleanLine(lines.Bytes(), words), '\n'))
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, lines.Err()
}

// cleanLine writes a log line again from the parts that are known to be safe. The log already hides text; this holds even if a line got in another way.
func cleanLine(line []byte, words []string) []byte {
	var in map[string]any
	if json.Unmarshal(line, &in) != nil {
		return []byte(`{"msg":"` + hidden + `"}`)
	}
	private := func(s string) bool {
		s = strings.ToLower(s)
		for _, w := range words {
			if strings.Contains(s, w) {
				return true
			}
		}
		return false
	}
	out := map[string]any{}
	for k, v := range in {
		if !codeShape.MatchString(k) || private(k) {
			continue
		}
		switch v := v.(type) {
		case float64, bool:
			out[k] = v
		case string:
			at, err := time.Parse(time.RFC3339Nano, v)
			switch {
			case k == "time" && err == nil:
				out[k] = at.UTC() // the time zone would tell where the person is
			case k == "msg" && codeShape.MatchString(v) && !private(v), k != "msg" && valueShape.MatchString(v) && !private(v):
				out[k] = v
			default:
				out[k] = hidden
			}
		default:
			out[k] = hidden
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return []byte(`{"msg":"` + hidden + `"}`)
	}
	return b
}

func describe(ctx context.Context, s *storage.Store) (About, error) {
	a := About{AppVersion: brand.Version, OS: runtime.GOOS, Arch: runtime.GOARCH, Counts: map[string]int64{}}
	var err error
	if a.SchemaVersion, err = s.SchemaVersion(ctx); err != nil {
		return a, err
	}
	for name, from := range map[string]string{
		"settings_changed":    `settings`,
		"folders_allowed":     `folder_grant WHERE state <> 'revoked'`,
		"folders_unavailable": `folder_grant WHERE state = 'unavailable'`,
		"network_requests":    `net_ledger`,
		"runs":                `run`,
		"runs_failed":         `run WHERE state = 'failed'`,
		"results":             `artifact`,
	} {
		var n int64
		if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM `+from).Scan(&n); err != nil {
			return a, fmt.Errorf("count %s: %w", name, err)
		}
		a.Counts[name] = n
	}
	return a, nil
}

// privateWords lists, in lower case, words that would tell who the person is or what they work on: their name, the computer, allowed folders and texts in settings.
func privateWords(ctx context.Context, s *storage.Store) ([]string, error) {
	var texts []string
	rows, err := s.DB.QueryContext(ctx, `SELECT path FROM folder_grant UNION SELECT value_json FROM settings UNION SELECT host FROM net_ledger`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		texts = append(texts, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if h, err := os.Hostname(); err == nil {
		texts = append(texts, h)
	}
	if u, err := user.Current(); err == nil {
		texts = append(texts, u.Username, u.Name, u.HomeDir)
	}
	var words []string
	for _, t := range texts {
		for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return strings.ContainsRune(`/\ ".,`, r) }) {
			// Shorter pieces are found inside almost every id. Numbers and on/off values say nothing.
			if len(w) >= 3 && w != "true" && w != "false" && strings.Trim(w, "0123456789") != "" {
				words = append(words, w)
			}
		}
	}
	return words, nil
}
