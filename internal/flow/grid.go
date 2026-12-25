package flow

import (
	"encoding/json"
	"math"
)

// MaxColumns is the most columns of a table.
const MaxColumns = 200

// Grid is the data of a Table value. A cell is a string, a float64, a bool or nil. A date is the string "2026-12-31", whatever the file looked like.
type Grid struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// Valid says whether every row has a cell for every column, and every column a name of its own.
func (g Grid) Valid() bool {
	seen := map[string]bool{}
	for _, c := range g.Columns {
		if c == "" || seen[c] {
			return false
		}
		seen[c] = true
	}
	for _, r := range g.Rows {
		if len(r) != len(g.Columns) {
			return false
		}
		for _, c := range r {
			switch x := c.(type) {
			case nil, string, bool:
			case float64:
				if math.IsInf(x, 0) || math.IsNaN(x) {
					return false
				}
			default:
				return false
			}
		}
	}
	return len(g.Columns) > 0 && len(g.Columns) <= MaxColumns
}

// TableValue makes a table. It returns false for one that is not Valid.
func TableValue(g Grid) (Value, bool) {
	if !g.Valid() {
		return Value{}, false
	}
	if g.Rows == nil {
		g.Rows = [][]any{}
	}
	return Value{Kind: Table, Data: must(g)}, true
}

func newTable(raw json.RawMessage) (Value, bool) {
	var g Grid
	if json.Unmarshal(raw, &g) != nil {
		return Value{}, false
	}
	return TableValue(g)
}

// Grid returns the data of a table.
func (v Value) Grid() (g Grid, ok bool) {
	return g, v.Kind == Table && json.Unmarshal(v.Data, &g) == nil && g.Valid()
}
