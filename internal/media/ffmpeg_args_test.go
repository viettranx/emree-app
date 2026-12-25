package media

import (
	"slices"
	"testing"
)

func TestFFmpegOpensNothingButTheFile(t *testing.T) {
	a := ffmpegArgs("/tmp/-i http:x.m4a")
	after := func(name string) string { return a[slices.Index(a, name)+1] }
	if after("-i") != "file:/tmp/-i http:x.m4a" || after("-protocol_whitelist") != "file,pipe" || after("-ar") != "16000" || slices.Index(a, "-format_whitelist") > slices.Index(a, "-i") {
		t.Fatal(a)
	}
}
