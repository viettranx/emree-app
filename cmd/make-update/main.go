// Command make-update writes the signed list of a release, which the app reads to update itself. It belongs to the release and not to the app.
//
//	make-update key <file>                          makes a key: the secret half goes to the file, the public half is printed for brand.json
//	make-update list <folder> <version>             writes update.json and its signature into a folder with the packages; UPDATE_SIGNING_KEY holds the secret half
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"localai/internal/brand"
	"localai/internal/update"
)

// The ending of the package that the app takes on each system. The disk image for the Mac is only for people.
var packages = map[string]string{"darwin-arm64": "-mac-arm64.zip", "windows-amd64": "-windows-x64-setup.exe", "windows-arm64": "-windows-arm64-setup.exe", "linux-amd64": "-ubuntu-amd64.deb"}

func main() {
	log.SetFlags(0)
	var err error
	switch {
	case len(os.Args) == 3 && os.Args[1] == "key":
		err = key(os.Args[2])
	case len(os.Args) == 4 && os.Args[1] == "list":
		err = list(os.Args[2], os.Args[3])
	default:
		err = fmt.Errorf("usage: make-update key <file> | make-update list <folder> <version>")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func key(file string) error {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never over another key
	if err != nil {
		return err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(private.Seed())); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(public))
	return f.Close()
}

func list(dir, version string) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("UPDATE_SIGNING_KEY")))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("UPDATE_SIGNING_KEY is missing or not a key")
	}
	l := update.List{Version: version, Files: map[string]update.File{}}
	for system, ending := range packages {
		found, _ := filepath.Glob(filepath.Join(dir, "*"+ending))
		if len(found) != 1 {
			return fmt.Errorf("%d packages end with %s, there has to be one", len(found), ending)
		}
		if l.Files[system], err = describe(found[0]); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), b)))
	// The same check as in the app, with the key built into it: a release that no app would take must not go out.
	if _, err := update.Read(b, signature, brand.Current.UpdateKey); err != nil {
		return fmt.Errorf("the app would refuse this list: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, update.ListName), b, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, update.SignatureName), signature, 0o644)
}

func describe(path string) (update.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return update.File{}, err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	return update.File{Name: filepath.Base(path), Size: n, SHA256: hex.EncodeToString(sum.Sum(nil))}, err
}
