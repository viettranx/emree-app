package clock

import (
	"testing"
	"time"
)

func TestNow(t *testing.T) {
	defer Set(Auto)
	for name, offset := range map[string]int{"Asia/Ho_Chi_Minh": 7, "Asia/Tokyo": 9, "Pacific/Honolulu": -10} {
		Set(name)
		now := Now()
		if _, got := now.Zone(); got != offset*3600 || time.Since(now).Abs() > time.Minute {
			t.Errorf("%s: %v", name, now)
		}
	}
	for _, name := range []string{Auto, "Nowhere/Town", ""} {
		Set(name)
		if Now().Location() != time.Local {
			t.Errorf("%q does not follow the computer", name)
		}
	}
	for _, name := range []string{"", "Local", "../etc/passwd", "Nowhere/Town"} {
		if _, err := Zone(name); err == nil {
			t.Errorf("%q passes as a time zone", name)
		}
	}
}
