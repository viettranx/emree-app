// Package clock tells the time where the person is: the zone of the computer, or the one chosen in the settings.
package clock

import (
	"errors"
	"sync/atomic"
	"time"
	_ "time/tzdata" // Windows has no list of time zones that Go can read
)

// Auto follows the computer.
const Auto = "auto"

var chosen atomic.Pointer[time.Location]

// Zone finds a time zone by its name, such as Asia/Tokyo. For Auto it is that of the computer.
func Zone(name string) (*time.Location, error) {
	switch name {
	case Auto:
		return time.Local, nil
	case "", "Local": // Go reads these as something else
		return nil, errors.New("no time zone")
	}
	return time.LoadLocation(name)
}

// Set chooses the zone. An unknown name falls back to the computer's.
func Set(name string) {
	zone, err := Zone(name)
	if err != nil {
		zone = time.Local
	}
	chosen.Store(zone)
}

// Now is the time there. Whoever writes a day or an hour for people uses it instead of time.Now.
func Now() time.Time {
	if zone := chosen.Load(); zone != nil {
		return time.Now().In(zone)
	}
	return time.Now()
}
