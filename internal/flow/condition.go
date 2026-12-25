package flow

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Condition compares a value, or a field of a record, with a fixed value.
type Condition struct {
	Field string          `json:"field,omitempty"`
	Op    string          `json:"op"` // eq, ne, gt, lt, contains or empty
	Value json.RawMessage `json:"value,omitempty"`
	Or    bool            `json:"or,omitempty"` // joined to the one before with "or" instead of "and"
}

// Holds tells whether a value meets the conditions; "and" binds stronger than "or". The failure data_missing means that a comparison had nothing to compare, and that the others do not settle it.
func Holds(list []Condition, v Value) (bool, *Failure) {
	var missing, gap *Failure // of all, and of the conditions that are joined by "and"
	all := true
	for i, c := range list {
		if i > 0 && c.Or {
			if all && gap == nil {
				return true, nil
			}
			if all {
				missing = gap
			}
			all, gap = true, nil
		}
		ok, none := c.holds(v)
		if none {
			gap = Fail("data_missing", "field", c.Field)
		}
		all = all && (ok || none)
	}
	if all && gap == nil {
		return true, nil
	}
	if all {
		missing = gap
	}
	return false, missing
}

func (c Condition) holds(v Value) (ok, missing bool) {
	raw := v.Data
	if v.List { // a whole list can be empty or not, and hold a text
		raw = must(v.Items)
	}
	if c.Field != "" {
		raw, _ = v.Field(c.Field)
	}
	none := empty(raw) || string(raw) == "{}"
	if c.Op == "empty" {
		return none, false
	}
	if none {
		return false, true
	}
	a, b := plain(raw), plain(c.Value)
	x, errX := strconv.ParseFloat(a, 64)
	y, errY := strconv.ParseFloat(b, 64)
	numbers := errX == nil && errY == nil
	if (c.Op == "gt" || c.Op == "lt") && !numbers && isDate(a) && isDate(b) { // these sort like texts
		return (c.Op == "gt") == (a > b) && a != b, false
	}
	switch c.Op {
	case "contains":
		return strings.Contains(strings.ToLower(a), strings.ToLower(b)), false
	case "gt":
		return numbers && x > y, !numbers
	case "lt":
		return numbers && x < y, !numbers
	case "ne":
		return a != b && !(numbers && x == y), false
	}
	return a == b || numbers && x == y, false
}

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// plain is the text of a value in one form, because the same Vietnamese letter can be stored in two ways.
func plain(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = string(raw)
	}
	return strings.TrimSpace(norm.NFC.String(s))
}
