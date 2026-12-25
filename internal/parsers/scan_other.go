//go:build !darwin

package parsers

// ReadsScans is false: this system brings no text recognition that knows Vietnamese.
func ReadsScans() bool { return false }

func wordsIn([]byte) ([]word, error) { return nil, &Error{Code: CodeScanned} }
