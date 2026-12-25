package settings

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"localai/internal/storage"
)

func TestSettings(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, err := Load(ctx, st.DB)
	if err != nil {
		t.Fatal(err)
	}
	if s.Int("engine.idle_unload_minutes") != 10 || s.Bool("network.offline_mode") {
		t.Fatal("defaults are not used")
	}
	changed := ""
	s.OnChange(func(k string) { changed += k + ";" })
	for key, raw := range map[string]string{"engine.idle_unload_minutes": `0`, "ui.theme": `"pink"`, "app.timezone": `"Nowhere/Town"`, "lan.enabled": `null`, "disk.min_free_gb": `"2"`} {
		if err := s.Set(ctx, key, json.RawMessage(raw)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s = %s gave %v", key, raw, err)
		}
	}
	if err := s.Set(ctx, "no.such", json.RawMessage(`1`)); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown key gave %v", err)
	}
	if err := s.Set(ctx, "ui.theme", json.RawMessage(`"dark"`)); err != nil {
		t.Fatal(err)
	}
	if changed != "ui.theme;" {
		t.Errorf("changes heard: %q", changed)
	}
	if s, err = Load(ctx, st.DB); err != nil || s.String("ui.theme") != "dark" {
		t.Fatal("the value is not kept", err)
	}
	if err := s.Reset(ctx, "ui.theme"); err != nil || s.String("ui.theme") != "system" {
		t.Fatal("reset failed", err)
	}
	var n int
	if err := st.DB.QueryRow(`SELECT count(*) FROM settings`).Scan(&n); err != nil || n != 0 {
		t.Fatal("defaults are stored", n, err)
	}
}

func TestEveryDefaultSuitsItsKey(t *testing.T) {
	for name, k := range keys {
		raw, _ := json.Marshal(k.def)
		if v, err := k.parse(raw); err != nil || v != k.def {
			t.Errorf("%s: %v %v", name, v, err)
		}
	}
}
