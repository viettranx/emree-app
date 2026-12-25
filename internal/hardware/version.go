package hardware

import "sync"

// SystemVersion is that of the running system, such as 14.6.1. It is empty when it cannot be read, and always on Linux, where nothing needs it.
var SystemVersion = sync.OnceValue(func() string {
	var p Profile
	for _, one := range systemParts(Options{}) {
		if one.name != PartOS {
			continue
		}
		if fill, err := one.read(); err == nil {
			fill(&p)
		}
	}
	return p.OS.Version
})
