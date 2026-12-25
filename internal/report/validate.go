package report

import (
	"fmt"
	"slices"
	"strings"

	"localai/internal/flow"
)

var (
	blockKinds = []string{KindFigures, KindChart, KindShare, KindAgeing, KindProgress, KindPanels, KindWaterfall, KindWatch, KindTable, KindPoints, KindTasks, KindTimeline, KindText, KindNote, KindSignatures}
	forms      = []string{"", "column", "stack", "line", "bar", "donut", "tree", "calendar", "mirror"}
	grains     = []string{"", "day", "week", "month", "quarter", "year", "weekday", "hour"}
	states     = []string{"", "done", "open", "doing", "late", "soon", "owed", "overdue", "due_soon", "sold", "cancelled", "returned", "occupied", "low", "out"}
	conditions = []string{"eq", "ne", "gt", "lt", "contains", "empty"}
	columnsOf  = []string{"", ColText, ColNumber, ColMoney, ColPercent, ColDay, ColStatus}
	compares   = []string{"", "before", "none"}
)

// knownRole takes a role of the dictionary, or a column by its own name.
func knownRole(id string) error {
	if name, own := strings.CutPrefix(id, "@"); own && strings.TrimSpace(name) != "" {
		return nil
	}
	if _, ok := RoleOf(id); !ok {
		return fmt.Errorf("unknown role %q", id)
	}
	return nil
}

func knownState(where string) error {
	if role, ok := strings.CutPrefix(where, "+"); ok {
		return knownRole(role)
	}
	if !slices.Contains(states, where) {
		return fmt.Errorf("unknown state %q", where)
	}
	return nil
}

func knownFilter(list []flow.Condition) error {
	for _, c := range list {
		if !slices.Contains(conditions, c.Op) {
			return fmt.Errorf("unknown comparison %q", c.Op)
		}
		if err := knownRole(c.Field); err != nil {
			return err
		}
	}
	return nil
}

// valid says whether a measure can be computed at all.
func (l *library) valid(m Measure) error {
	if _, err := l.depth(m, nil); err != nil {
		return err
	}
	if err := knownState(m.Where); err != nil {
		return err
	}
	if err := knownFilter(m.Filter); err != nil {
		return err
	}
	if m.Metric != "" && (m.Op != "" || len(m.Of) > 0 || m.A != "" || m.B != "") {
		return fmt.Errorf("the metric %s cannot be computed in another way", m.Metric)
	}
	if !slices.Contains(ops, m.Op) || !slices.Contains(compares, m.Compare) || !slices.Contains(columnsOf, m.Kind) || !slices.Contains([]string{"", "due_state", "task_state"}, m.Calc) {
		return fmt.Errorf("unknown op %q, comparison %q, kind %q or calculation %q", m.Op, m.Compare, m.Kind, m.Calc)
	}
	for _, t := range m.Of {
		role, _, _ := term(t)
		if err := knownRole(role); err != nil {
			return err
		}
		// A rate of several rows is computed again from its parts. Its own values may only be looked at row by row.
		if kindOf(role) == isPercent && m.Op != "row" {
			return fmt.Errorf("%q is a rate and cannot be added up or averaged", role)
		}
	}
	if m.Role != "" {
		return knownRole(strings.TrimSuffix(m.Role, "?"))
	}
	if strings.HasPrefix(m.Op, "distinct") {
		return fmt.Errorf("%s needs a role", m.Op)
	}
	return nil
}

// valid says whether every block of a template can be computed when its columns are there.
func (t Template) valid() error {
	if t.ID == "" || t.Name == "" || t.Title == "" || len(t.Blocks) == 0 {
		return fmt.Errorf("the id, the name, the title or the blocks are missing")
	}
	tables := map[string]bool{"": true}
	for _, s := range t.Tables {
		for _, r := range slices.Concat(append(s.Needs, s.Roles, s.Main, s.Words)...) {
			if _, ok := RoleOf(r); !ok {
				return fmt.Errorf("table %s: unknown role %q", s.ID, r)
			}
		}
		for _, r := range slices.Concat(s.Main, s.Words) {
			if !slices.Contains(s.Roles, r) {
				return fmt.Errorf("table %s: %q is not among its roles", s.ID, r)
			}
		}
		tables[s.ID] = true
	}
	for _, r := range t.Filters {
		if err := knownRole(r); err != nil {
			return err
		}
	}
	if t.Switch != "" && t.Switch != SwitchPeriod {
		if err := knownRole(t.Switch); err != nil {
			return err
		}
	}
	if t.Period != nil {
		if err := t.Period.valid(); err != nil {
			return err
		}
	}
	fields := map[string]bool{"": true, "prepared_by": true, "chief_accountant": true, "director": true}
	for _, f := range t.Fields {
		fields[f.ID] = true
	}
	for i, s := range t.Blocks {
		if err := s.valid(tables, fields); err != nil {
			return fmt.Errorf("block %d %q: %w", i+1, s.Title, err)
		}
	}
	return nil
}

func (s Step) valid(tables, fields map[string]bool) error {
	if !slices.Contains(blockKinds, s.Kind) || !slices.Contains(forms, s.Form) || !slices.Contains(grains, s.Grain) {
		return fmt.Errorf("unknown kind %q, form %q or grain %q", s.Kind, s.Form, s.Grain)
	}
	for _, m := range s.measures() {
		if !tables[m.Table] {
			return fmt.Errorf("unknown table %q", m.Table)
		}
		if err := metrics().valid(m); err != nil {
			return err
		}
	}
	by := slices.Concat(s.By, s.Split, s.Watch)
	for _, f := range s.Steps {
		by = append(by, f.By...)
	}
	if s.Sort != "" {
		by = append(by, strings.TrimPrefix(s.Sort, "-"))
	}
	for _, r := range by {
		if err := knownRole(r); err != nil {
			return err
		}
	}
	if f := metrics().formula(s.Measure); (s.Kind == KindShare || s.Kind == KindWatch || s.Form == "stack") && !f.adds() {
		return fmt.Errorf("the parts of %q do not add up to a whole", f.Label)
	}
	if (s.Form == "donut" || s.Form == "tree") && s.Kind != KindShare || (s.Form == "calendar" || s.Form == "mirror") && s.Kind != KindChart || s.Form == "mirror" && len(s.Series) != 2 || s.Kind == KindPanels && len(s.Series) != 2 || s.Kind == KindWaterfall && len(s.Steps) > maxSteps {
		return fmt.Errorf("a form or a number of parts that a %s cannot have", s.Kind)
	}
	for _, f := range append([]FactStep{{Field: s.Field}}, s.Signers...) {
		if !fields[f.Field] {
			return fmt.Errorf("unknown field %q", f.Field)
		}
	}
	if !tables[s.Table] {
		return fmt.Errorf("unknown table %q", s.Table)
	}
	return nil
}
