// Command catalogue-sign makes key pairs for the catalogue and signs it. A private key is never printed and never put in a repository.
//
//	catalogue-sign keygen -key <new file outside any repository>
//	catalogue-sign sign   -key <key file> -list catalogue.json     writes catalogue.json.sig
//	catalogue-sign verify -public <base64> -list catalogue.json
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"localai/internal/catalogue"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "catalogue-sign:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("say keygen, sign or verify")
	}
	set := flag.NewFlagSet(args[0], flag.ContinueOnError)
	key := set.String("key", "", "private key file")
	list := set.String("list", "", "catalogue file")
	public := set.String("public", "", "public key in base64")
	if err := set.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "keygen":
		return keygen(*key, out)
	case "sign":
		return sign(*key, *list, out)
	case "verify":
		return verify(*public, *list, out)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// outside refuses a place inside a git repository, where the key could be committed. Links are followed first.
func outside(path string) error {
	if path == "" {
		return errors.New("-key is missing")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return err
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return errors.New("the key file must be outside any repository")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		up := filepath.Dir(dir)
		if up == dir {
			return nil
		}
		dir = up
	}
}

func keygen(path string, out io.Writer) error {
	if err := outside(path); err != nil {
		return err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return err
	}
	// An existing key is never replaced: the lists it signed could not be renewed any more.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "public key:", base64.StdEncoding.EncodeToString(public))
	return err
}

func readKey(path string) (ed25519.PrivateKey, error) {
	if err := outside(path); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("this is not a key file")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("this is not a key file")
	}
	private, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("this is not an Ed25519 key")
	}
	return private, nil
}

func sign(keyPath, listPath string, out io.Writer) error {
	private, err := readKey(keyPath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(listPath)
	if err != nil {
		return err
	}
	l, err := catalogue.Parse(data, "999999.0.0")
	if err != nil {
		return err
	}
	if err := l.ReadyToSign(); err != nil {
		return err
	}
	if err := os.WriteFile(listPath+".sig", catalogue.Sign(private, data), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "signed serial %d, %d models\n", l.Serial, len(l.Models))
	return err
}

func verify(public, listPath string, out io.Writer) error {
	k, err := catalogue.ReadPublicKey(public)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(listPath)
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(listPath + ".sig")
	if err != nil {
		return err
	}
	if err := catalogue.Verify([]ed25519.PublicKey{k}, data, sig); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "the signature is good")
	return err
}
