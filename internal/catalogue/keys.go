package catalogue

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// releaseKeys are the public keys, in base64: the current one and the next one, so that the first can be replaced.
// Both are empty until the real keys exist. Until then the only list that is trusted is the one built into the app.
var releaseKeys = [2]string{"", ""}

var (
	// ErrNoKeys means the app has no public key yet, so no list from outside can be trusted.
	ErrNoKeys = errors.New("there is no key to check a catalogue with")
	// ErrSignature means none of the keys signed these bytes.
	ErrSignature = errors.New("the signature of the catalogue is wrong")
)

// Keys returns the public keys built into the app. Development code may give its own keys to Open instead.
func Keys() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, s := range releaseKeys {
		if k, err := ReadPublicKey(s); err == nil {
			out = append(out, k)
		}
	}
	return out
}

// ReadPublicKey reads a key in the form the signing tool prints.
func ReadPublicKey(s string) (ed25519.PublicKey, error) {
	k, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(s))
	if err != nil || len(k) != ed25519.PublicKeySize {
		return nil, errors.New("not a public key")
	}
	return k, nil
}

// Sign returns the content of the signature file for these exact bytes.
func Sign(key ed25519.PrivateKey, data []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, data)) + "\n")
}

// Verify checks the exact bytes of a list against the content of its signature file.
func Verify(keys []ed25519.PublicKey, data, signature []byte) error {
	if len(keys) == 0 {
		return ErrNoKeys
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(signature)))
	if err != nil {
		return ErrSignature
	}
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, data, sig) {
			return nil
		}
	}
	return ErrSignature
}
