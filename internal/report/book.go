package report

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Book is the tables of a report, read and corrected once. Reports for other periods, filters and blocks are made from it without reading the tables again.
type Book struct {
	sheets map[string]*sheet
	own    []string // the columns that were read by their own names
	today  time.Time
}

// Read prepares the tables for a template. Today is the day debts and tasks are measured against: 2026-12-24.
func Read(t Template, tables map[string]Source, today string) *Book {
	k := &Book{sheets: map[string]*sheet{}, own: t.ownColumns()}
	k.today, _ = dayOf(today)
	for i, spec := range t.Tables {
		src, ok := tables[spec.ID]
		if !ok {
			continue
		}
		if spec.ID == Earlier && i > 0 { // it has the columns of the first table
			if spec.Main = t.Tables[0].Main; src.Roles == nil {
				src.Roles = tables[t.Tables[0].ID].Roles
			}
		}
		k.sheets[spec.ID] = prepare(spec, src, k.today, k.own)
	}
	return k
}

// Holds says whether every column a template names was read.
func (k *Book) Holds(t Template) bool {
	return !slices.ContainsFunc(t.ownColumns(), func(c string) bool { return !slices.Contains(k.own, c) })
}

// fresh returns the sheet as it was read. What a report remembers about it stays with that report.
func (s *sheet) fresh() *sheet {
	out := *s
	out.memory = newMemory(slices.Clone(s.notices))
	if s.lines != nil {
		lines := *s.lines
		lines.memory = out.memory
		out.lines = &lines
	}
	return &out
}

// builder cuts the tables to the period and to the rows that are asked for.
func (k *Book) builder(t Template, in Input) *builder {
	b := &builder{t: t, in: in, today: k.today, sheets: map[string]*sheet{}, earlier: map[string]*sheet{}, said: map[string]bool{}, period: in.Head.Period}
	if in.Rows <= 0 {
		b.in.Rows = usualRows
	}
	for id, s := range k.sheets {
		b.sheets[id] = s.fresh()
	}
	b.periods()
	b.only()
	for _, set := range []map[string]*sheet{b.sheets, b.earlier} {
		for _, s := range set {
			if s.peers = set; s.lines != nil {
				s.lines.peers = set
			}
		}
	}
	return b
}

// only keeps the rows the filters let through, in every table that has their columns.
func (b *builder) only() {
	if len(b.in.Where) == 0 {
		return
	}
	for id, s := range b.sheets {
		b.sheets[id] = s.only(b.in.Where)
	}
	for id, s := range b.earlier {
		if s = s.only(b.in.Where); len(s.rows) > 0 {
			b.earlier[id] = s
		} else {
			delete(b.earlier, id)
		}
	}
}

func (s *sheet) only(where map[string][]string) *sheet {
	keep := map[int][]string{}
	from := s
	for role, values := range where {
		if at, ok := s.cols[role]; ok && len(values) > 0 {
			from = from.by(role) // the total of an order does not belong to one of its products
			for _, v := range values {
				if v = strings.ToLower(strings.TrimSpace(v)); v == strings.ToLower(nameless()) {
					v = ""
				}
				keep[at] = append(keep[at], v)
			}
		}
	}
	if len(keep) == 0 {
		return s
	}
	out := *from
	cut := func(rows [][]any) (list [][]any) {
		for _, r := range rows {
			ok := true
			for at, values := range keep {
				if ok = slices.Contains(values, strings.ToLower(textOf(r[at]))); !ok {
					break
				}
			}
			if ok {
				list = append(list, r)
			}
		}
		return list
	}
	out.rows, out.all = cut(s.rows), cut(s.all)
	out.settle()
	return &out
}

// onlyFacts says above the report which rows it is about.
func (b *builder) onlyFacts() (out []Fact) {
	for _, role := range slices.Sorted(maps.Keys(b.in.Where)) {
		values := b.in.Where[role]
		for _, t := range b.t.Tables {
			if s := b.sheets[t.ID]; s != nil && s.has(role) && len(values) > 0 {
				out = append(out, Fact{s.names[role], strings.Join(values, ", ")})
				break
			}
		}
	}
	return out
}
