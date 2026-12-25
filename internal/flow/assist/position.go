package assist

import (
	"math"

	"localai/internal/flow"
)

// The spaces of the canvas: a node is about 228 wide, and nodes of one column stand about 146 apart.
const (
	column = 300
	row    = 146
	width  = 228
)

// put gives a node a free position right of what it needs, or else left of what needs it. The other nodes stay where they are.
func (d *draft) put(w *flow.Workflow, id string) {
	n := node(w, id)
	var before, after []*flow.Node
	for _, e := range w.Edges {
		if e.To == id && e.From != id {
			if x := node(w, e.From); x != nil {
				before = append(before, x)
			}
		}
		if e.From == id && e.To != id {
			if x := node(w, e.To); x != nil {
				after = append(after, x)
			}
		}
	}
	var at [2]float64
	switch {
	case len(before) > 0:
		at = [2]float64{edge(before, 1) + column, middle(before)}
	case len(after) > 0:
		at = [2]float64{edge(after, -1) - column, middle(after)}
	default: // right of everything
		var all []*flow.Node
		for i := range w.Nodes {
			if w.Nodes[i].ID != id {
				all = append(all, &w.Nodes[i])
			}
		}
		if len(all) > 0 {
			at = [2]float64{edge(all, 1) + column, all[len(all)-1].Pos[1]}
		}
	}
	d.loose[id] = len(before)+len(after) == 0
	for i := 0; i <= 4*len(w.Nodes); i++ { // below, above, further below and so on
		y := at[1] + float64((i+1)/2*row)
		if i%2 == 0 {
			y = at[1] - float64(i/2*row)
		}
		if n.Pos = [2]float64{at[0], y}; free(w, n) {
			return
		}
	}
}

// edge is the furthest place to the right (1) or to the left (-1).
func edge(list []*flow.Node, side float64) float64 {
	x := list[0].Pos[0]
	for _, n := range list {
		if (n.Pos[0]-x)*side > 0 {
			x = n.Pos[0]
		}
	}
	return x
}

func middle(list []*flow.Node) float64 {
	y := 0.0
	for _, n := range list {
		y += n.Pos[1] / float64(len(list))
	}
	return math.Round(y)
}

func free(w *flow.Workflow, n *flow.Node) bool {
	for i := range w.Nodes {
		o := &w.Nodes[i]
		if dx, dy := o.Pos[0]-n.Pos[0], o.Pos[1]-n.Pos[1]; o.ID != n.ID && dx > -width && dx < width && dy > -row && dy < row {
			return false
		}
	}
	return true
}
