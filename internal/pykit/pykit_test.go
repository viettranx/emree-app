package pykit

import (
	"testing"

	"localai/internal/catalogue"
)

func TestSystem(t *testing.T) {
	mac := catalogue.Requires{OS: "darwin", MinOS: "14.0", Arch: "arm64"}
	for _, c := range []struct {
		on   System
		need catalogue.Requires
		want bool
	}{
		{System{"darwin", "26.5.1", "arm64"}, mac, true},
		{System{"darwin", "14.0", "arm64"}, mac, true},
		{System{"darwin", "13.7.8", "arm64"}, mac, false},
		{System{"darwin", "", "arm64"}, mac, false},
		{System{"darwin", "26.5.1", "amd64"}, mac, false},
		{System{"linux", "", "amd64"}, catalogue.Requires{OS: "linux", Arch: "amd64"}, true},
	} {
		if got := c.on.runs(c.need); got != c.want {
			t.Errorf("%+v: %v", c.on, got)
		}
	}
}
