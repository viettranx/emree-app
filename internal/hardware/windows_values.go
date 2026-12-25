package hardware

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// The helpers here take plain values from Windows. They have no build tag, so that they are tested on every system.

// countRecords counts records that each carry their own size in the second 32-bit field.
func countRecords(buf []byte) int {
	n := 0
	for len(buf) >= 8 {
		size := int(binary.LittleEndian.Uint32(buf[4:]))
		if size < 8 || size > len(buf) {
			break
		}
		n, buf = n+1, buf[size:]
	}
	return n
}

// plainSpaces removes the padding some processors have in their names.
func plainSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

// driverVersion turns the number Windows keeps into the version people know.
func driverVersion(vendor string, packed uint64) string {
	if packed == 0 {
		return ""
	}
	a, b, c, d := packed>>48, packed>>32&0xffff, packed>>16&0xffff, packed&0xffff
	if vendor == NVIDIA {
		// NVIDIA hides its own number in the last five digits: 32.0.15.8157 is driver 581.57.
		n := c%10*10000 + d
		return fmt.Sprintf("%d.%02d", n/100, n%100)
	}
	return fmt.Sprintf("%d.%d.%d.%d", a, b, c, d)
}
