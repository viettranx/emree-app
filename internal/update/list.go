package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

// The names of the two files that every release has next to the packages.
const (
	ListName      = "update.json"
	SignatureName = "update.json.sig"
)

const mostBytes = 2 << 30

// ErrList means that the list of a release cannot be trusted or read.
var ErrList = errors.New("the list of the release is not valid")

// List describes the newest release.
type List struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"` // by system, such as darwin-arm64
}

// File is a package of the app.
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Read checks the signature before it looks at anything else.
func Read(list, signature []byte, key string) (List, error) {
	public, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return List{}, ErrList
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || !ed25519.Verify(public, list, sig) {
		return List{}, ErrList
	}
	var l List
	if json.Unmarshal(list, &l) != nil || !valid(l.Version) {
		return List{}, ErrList
	}
	for _, f := range l.Files {
		sum, err := hex.DecodeString(f.SHA256)
		if err != nil || len(sum) != 32 || f.Size <= 0 || f.Size > mostBytes || f.Name == "." || f.Name != filepath.Base(f.Name) || !filepath.IsLocal(f.Name) || strings.ContainsAny(f.Name, `/\:`) {
			return List{}, ErrList
		}
	}
	return l, nil
}

// numbers reads a version such as 1.20.3. A version with anything else in it, like the one of a trial build, is not one of a release.
func numbers(version string) (out [3]int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || strconv.Itoa(n) != p {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func valid(version string) bool { _, ok := numbers(version); return ok }

func newer(a, b string) bool {
	x, _ := numbers(a)
	y, _ := numbers(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
