//go:build !windows

package vcruntime

import "errors"

func installed() uint32 { return least } // other systems bring what the engines need

func install(string) (int, error) { return 0, errors.ErrUnsupported }
