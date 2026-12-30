// Command speech-worker holds the speech engine where the app is made for another processor than the engine.
// Windows on ARM runs it as an x64 program. Everywhere else the app does this itself, as "worker speech".
package main

import (
	"os"

	"localai/internal/speech"
)

func main() {
	if speech.RunChild(os.Stdin, os.Stdout) != nil {
		os.Exit(1)
	}
}
