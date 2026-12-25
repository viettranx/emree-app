package web

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSilentKeychain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		before := fetch
		stuck := make(chan struct{})
		asked := 0
		fetch = func(string, string) (string, error) { asked++; <-stuck; return "key", nil }
		defer func() { close(stuck); fetch = before; silent.Store(0) }()
		began := time.Now()
		for _, s := range withKey {
			if (Keys{"test"}).Has(s) {
				t.Error("a key out of nothing")
			}
		}
		if took := time.Since(began); took > answerTime || asked != 1 {
			t.Error("waited too long", took, asked)
		}
	})
}
