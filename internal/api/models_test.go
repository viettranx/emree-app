package api

import (
	"slices"
	"testing"
	"time"

	"localai/internal/models"
)

func TestModelsOffline(t *testing.T) {
	c, _, _ := start(t)
	if r := NewSettingsService(c).Set(t.Context(), "network.offline_mode", true); !r.OK { // nothing may be fetched here
		t.Fatal(r.Error)
	}
	s := NewModelsService(c)
	find := func(id string) models.Model {
		t.Helper()
		r := s.GetModels(t.Context())
		if !r.OK {
			t.Fatal(r.Error)
		}
		i := slices.IndexFunc(r.Data.Models, func(m models.Model) bool { return m.ID == id })
		if i < 0 {
			t.Fatal("not listed:", id)
		}
		return r.Data.Models[i]
	}
	const id = "hy-mt3-1.8b-q4"
	if m := find(id); m.Installed || !m.Offered || m.Download != nil {
		t.Fatalf("%+v", m)
	}
	if r := s.UseFor(t.Context(), "translate", id); r.OK || r.Error.Code != "model_unknown" {
		t.Fatalf("a model that is not installed was chosen: %+v", r)
	}
	if r := s.Download(t.Context(), "nothing"); r.OK || r.Error.Code != "model_not_listed" {
		t.Fatalf("%+v", r)
	}
	if r := s.Download(t.Context(), id); !r.OK {
		t.Fatal(r.Error)
	}
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if d := find(id).Download; d != nil && d.Code == "offline" {
			break
		} else if time.Now().After(until) {
			t.Fatalf("%+v", d)
		}
	}
	if r := s.Cancel(t.Context(), id); !r.OK || find(id).Download != nil {
		t.Fatalf("%+v", r)
	}
}
