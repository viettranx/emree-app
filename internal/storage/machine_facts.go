package storage

import (
	"io/fs"
	"os"
)

// MachineFacts gives read access to the folder "/", where Linux keeps the facts about the machine as files. Only the hardware probe gets it.
func MachineFacts() fs.FS { return os.DirFS("/") }
