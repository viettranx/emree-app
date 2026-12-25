package report

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"localai/internal/flow"
)

// reads lists the roles a state reads. One of the alternatives in each group must have a column.
func reads(where string) [][]string {
	switch where {
	case "", "sold": // without a column for the state every order counts as sold
		return nil
	case "done", "open":
		return [][]string{{"status", "progress"}}
	case "late", "soon", "doing":
		return [][]string{{"status", "progress"}, {"due"}}
	case "owed":
		return [][]string{{"remaining"}}
	case "overdue", "due_soon":
		return [][]string{{"remaining"}, {"due"}}
	case "cancelled", "returned", "occupied":
		return [][]string{{"status"}}
	case "low":
		return [][]string{{"on_hand"}, {"min_stock"}}
	case "out":
		return [][]string{{"on_hand"}}
	}
	if role, ok := strings.CutPrefix(where, "+"); ok {
		return [][]string{{role}}
	}
	return [][]string{{"\x00"}} // a state nobody knows holds for no table
}

func (s *sheet) can(where string) bool {
	for _, group := range reads(where) {
		if !slices.ContainsFunc(group, func(r string) bool { return s.has(r) }) {
			return false
		}
		if slices.Contains(group, "due") && s.today.IsZero() { // nobody said what day it is
			return false
		}
	}
	return true
}

const week = 7

// overdue returns the days since a row was due: below zero when it is not due yet.
func (s *sheet) overdue(row []any) (days int, ok bool) {
	d, ok := s.day(row, "due")
	return int(s.today.Sub(d).Hours() / 24), ok && !s.today.IsZero()
}

func (s *sheet) done(row []any) bool {
	if p, ok := s.cell(row, "progress").(float64); ok && p >= 100 {
		return true
	}
	return toneOf(s.text(row, "status"), nil) == Good
}

func (s *sheet) match(row []any, where string) bool {
	switch where {
	case "":
		return true
	case "done":
		return s.done(row)
	case "open":
		return !s.done(row)
	case "owed":
		v, _ := s.measure(row, []string{"remaining"}, nil)
		return v > 0
	case "sold":
		return s.orderState(row) == ""
	case "cancelled", "returned":
		return s.orderState(row) == where
	case "occupied":
		return isOccupied(s.text(row, "status"))
	case "out":
		v, ok := s.cell(row, "on_hand").(float64)
		return ok && v <= 0
	case "low":
		v, ok := s.cell(row, "on_hand").(float64)
		least, known := s.cell(row, "min_stock").(float64)
		return ok && known && v > 0 && v <= least
	}
	if role, ok := strings.CutPrefix(where, "+"); ok {
		v, _ := s.cell(row, role).(float64)
		return v > 0
	}
	days, dated := s.overdue(row)
	switch where {
	case "late":
		return !s.done(row) && dated && days > 0
	case "doing":
		return !s.done(row) && !(dated && days > 0)
	case "soon":
		return !s.done(row) && dated && days <= 0 && days >= -week
	case "overdue":
		return s.match(row, "owed") && dated && days > 0
	case "due_soon":
		return s.match(row, "owed") && dated && days <= 0 && days >= -week
	}
	return false
}

// orderState reads whether an order was cancelled or returned. A table has few different states, so each is read once.
func (s *sheet) orderState(row []any) string {
	text, ok := s.cell(row, "status").(string)
	if !ok {
		return ""
	}
	state, seen := s.states[text]
	if !seen {
		state = orderStateOf(text)
		s.states[text] = state
	}
	return state
}

func (s *sheet) filter(rows [][]any, where string) [][]any {
	if where == "" || where == "sold" && !s.has("status") {
		return rows
	}
	var out [][]any
	for _, r := range rows {
		if s.match(r, where) {
			out = append(out, r)
		}
	}
	return out
}

// meeting returns the rows that meet conditions on their roles. They are the conditions of the table nodes, decided by the same code.
// A column has few different values, so rows with the same cells are decided once.
func (s *sheet) meeting(rows [][]any, when []flow.Condition) [][]any {
	if len(when) == 0 {
		return rows
	}
	decided := map[string]bool{}
	var out [][]any
	for _, r := range rows {
		cells := make(map[string]any, len(when))
		for _, c := range when {
			switch x := s.cell(r, c.Field).(type) {
			case time.Time:
				cells[c.Field] = x.Format(time.DateOnly)
			case unreadable:
			default:
				cells[c.Field] = x
			}
		}
		raw, err := json.Marshal(cells)
		if err != nil {
			continue
		}
		yes, known := decided[string(raw)]
		if !known {
			if v, ok := flow.NewValue(flow.JSON, raw); ok {
				yes, _ = flow.Holds(when, v) // a cell with nothing to compare does not meet the condition
			}
			decided[string(raw)] = yes
		}
		if yes {
			out = append(out, r)
		}
	}
	return out
}
