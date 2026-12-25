package main

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bundled "localai/catalogue"
	"localai/internal/catalogue"
)

func TestKeysAndSigning(t *testing.T) {
	dir := t.TempDir()
	key, list := filepath.Join(dir, "dev.pem"), filepath.Join(dir, "catalogue.json")
	var out bytes.Buffer
	if err := run([]string{"keygen", "-key", key}, &out); err != nil {
		t.Fatal(err)
	}
	public := strings.TrimSpace(strings.TrimPrefix(out.String(), "public key: "))
	b, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	if block, _ := pem.Decode(b); block == nil || len(strings.Fields(out.String())) != 3 {
		t.Fatal("not a key file, or more than the public key was printed")
	}
	if err := run([]string{"keygen", "-key", key}, &out); err == nil {
		t.Error("a key file was replaced")
	}

	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"keygen", "-key", filepath.Join(repo, "a", "dev.pem")}, &out); err == nil {
		t.Error("a key was written into a repository")
	}

	write := func(l *catalogue.List) {
		b, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(list, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := catalogue.Parse(bundled.List, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	l.Models = l.Models[:1]
	write(l)
	if err := run([]string{"sign", "-key", key, "-list", list}, &out); err == nil {
		t.Error("a list with a gap in a licence record was signed")
	}
	l.Models[0].Licence.NoticeFile = "notice.txt"
	write(l)
	if err := run([]string{"sign", "-key", key, "-list", list}, &out); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify", "-public", public, "-list", list}, &out); err != nil {
		t.Error(err)
	}
}
