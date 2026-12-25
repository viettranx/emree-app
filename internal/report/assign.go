package report

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"slices"
	"strings"

	"localai/internal/lang"
)

// Choices are what is known about the columns before anything is guessed: role to column name.
type Choices struct {
	Said       map[string]string // what the person says about this table: wins over everything
	Remembered map[string]string // what the person chose before for a table with the same headers
}

// Assignment says which column has which role, and what was not certain about it.
type Assignment struct {
	Roles   map[string]string // of the whole dictionary, not only what the template lists
	Profile string            // the export the table looks like
	Notices []Notice          // questions with their candidates, and columns whose cells do not fit their name
}

// Drop takes out the roles that the person said no column has.
func (a *Assignment) Drop(said map[string]string) {
	for role, column := range said {
		if column == "" {
			delete(a.Roles, role)
			a.Notices = slices.DeleteFunc(a.Notices, func(n Notice) bool { return n.Role == role })
		}
	}
}

// HeadersKey names a header row, so that a choice can be found again for the next file of the same kind.
func HeadersKey(columns []string) string {
	h := sha256.New()
	for _, c := range columns {
		h.Write([]byte(formOf(c).accented + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

const (
	sameName    = 100
	otherName   = 90
	partOfName  = 60
	speaksNot   = 50
	otherAccent = 15 // the letters are the same and the accents are not
	nothingInIt = 20 // an empty column is a poor candidate
	sureName    = 70 // from here on the whole name is known
	enough      = 40
	close       = 10 // two candidates nearer than this are a question
	judged      = 200
	shortest    = 4 // a shorter word inside a longer name says nothing: "chi" is also in "địa chỉ"
)

// score says how well a column name fits a role, and which of the role's names it was.
func (d *dictionary) score(column nameForm, role int) (score, which int) {
	for i, n := range d.names[role] {
		s := 0
		switch {
		case n.plain == "" || column.plain == "":
		case n.plain == column.plain:
			if s = otherName; n.own {
				s = sameName
			}
			if n.accented != column.accented && !plainLetters(column.accented) {
				s -= otherAccent
			}
		case len(n.plain) >= shortest && hasWord(column.plain, n.plain):
			s = partOfName
		}
		if s > score {
			score, which = s, i
		}
	}
	if score > 0 && slices.ContainsFunc(d.not[role], func(w string) bool { return hasWord(column.plain, w) }) {
		score -= speaksNot
	}
	return score, which
}

func plainLetters(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r > 127 })
}

// looks is what the first cells of a column are.
type looks struct{ filled, numbers, days int }

func look(t Table, column int) (l looks) {
	for _, r := range t.Rows[:min(len(t.Rows), judged)] {
		if column >= len(r) || vacant(r[column]) {
			continue
		}
		l.filled++
		if _, ok := number(r[column]); ok {
			l.numbers++
		} else if _, ok := dayOf(r[column]); ok {
			l.days++
		}
	}
	return l
}

// fits says whether the cells can be what a role says. An empty column fits everything.
func (l looks) fits(kind string) bool {
	most := func(n int) bool { return n*5 >= l.filled*4 }
	switch {
	case l.filled == 0 || kind == isCode:
		return true
	case numeric(kind):
		return most(l.numbers)
	case kind == isDate:
		return most(l.days)
	}
	return most(l.filled - l.numbers)
}

type pair struct {
	column, role   int
	score, which   int
	tier, position int
}

// Assign finds out what the columns mean: what the person says, what was chosen before, a confirmed export, then names and cells.
// It never chooses between two likely columns in silence: the question comes back with the candidates, and the likeliest name is taken meanwhile.
func (t TableSpec) Assign(table Table, known Choices) Assignment {
	return t.assign(roles(), table, known)
}

func (t TableSpec) assign(d *dictionary, table Table, known Choices) Assignment {
	out := Assignment{Roles: map[string]string{}}
	taken := make([]bool, len(table.Columns))
	fix := func(role, column string) {
		i := slices.Index(table.Columns, column)
		if _, ok := d.at[role]; ok && i >= 0 && !taken[i] && out.Roles[role] == "" {
			out.Roles[role], taken[i] = column, true
		}
	}
	for _, choice := range []map[string]string{known.Said, known.Remembered} {
		for _, r := range d.Roles { // in the order of the dictionary, so that the result does not depend on a map
			if choice[r.ID] != "" {
				fix(r.ID, choice[r.ID])
			}
		}
	}
	names := make([]nameForm, len(table.Columns))
	seen := make([]looks, len(table.Columns))
	for i, c := range table.Columns {
		names[i], seen[i] = formOf(c), look(table, i)
	}
	profile := d.profile(names)
	hint := map[int]int{} // column to the role an export gives it
	if profile != nil {
		out.Profile = profile.ID
		for c, id := range profile.Roles {
			for i, n := range names {
				if n.plain != formOf(c).plain {
					continue
				}
				if hint[i] = d.at[id]; profile.Confirmed {
					fix(id, table.Columns[i])
				}
			}
		}
	}

	pairs, refused := t.pairs(d, names, seen, hint)
	slices.SortStableFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.tier, b.tier), cmp.Compare(b.score, a.score), cmp.Compare(a.position, b.position), cmp.Compare(a.which, b.which), cmp.Compare(a.column, b.column))
	})
	chosen := map[int]pair{}
	for _, p := range pairs {
		id := d.Roles[p.role].ID
		if taken[p.column] || out.Roles[id] != "" {
			continue
		}
		out.Roles[id], taken[p.column], chosen[p.role] = table.Columns[p.column], true, p
	}
	spoken := func(column int) bool { // for a role the template asks for
		return slices.ContainsFunc(t.Roles, func(id string) bool { return out.Roles[id] == table.Columns[column] })
	}
	for _, id := range t.Roles {
		role, ok := d.at[id]
		if !ok {
			continue
		}
		if p, ok := chosen[role]; ok {
			var others []int
			for _, q := range pairs {
				if q.role == role && !spoken(q.column) && p.score-q.score <= close && !slices.Contains(others, q.column) {
					others = append(others, q.column)
				}
			}
			if len(others) > 0 {
				notice := whichColumn(d.Roles[role], table, append([]int{p.column}, others...))
				for other, column := range out.Roles { // a column has one role
					if column == notice.Choices[0].Column && other != id {
						delete(out.Roles, other)
					}
				}
				out.Roles[id] = notice.Choices[0].Column
				out.Notices = append(out.Notices, notice)
			}
		} else if i := slices.IndexFunc(refused, func(p pair) bool { return p.role == role && !taken[p.column] }); i >= 0 && out.Roles[id] == "" {
			out.Notices = append(out.Notices, notWhatItSays(d.Roles[role], table.Columns[refused[i].column]))
		}
	}
	return out
}

// pairs lists every column that may have a role. Refused are the ones whose name fits and whose cells do not.
func (t TableSpec) pairs(d *dictionary, names []nameForm, seen []looks, hint map[int]int) (pairs, refused []pair) {
	for c := range names {
		for r, role := range d.Roles {
			score, which := d.score(names[c], r)
			if at, ok := hint[c]; ok && at == r {
				score = max(score, otherName+close/2)
			}
			position := slices.Index(t.Roles, role.ID)
			p := pair{column: c, role: r, which: which, position: position}
			if position < 0 { // the template does not ask for it, but it still tells what the column is
				p.tier, p.position = 1, len(t.Roles)
			}
			if score < sureName {
				p.tier += 2
			}
			if seen[c].filled == 0 {
				score -= nothingInIt
			}
			if p.score = score; score < enough {
				continue
			}
			if !slices.Contains(t.Words, role.ID) && !seen[c].fits(role.Kind) {
				if p.tier == 0 {
					refused = append(refused, p)
				}
				continue
			}
			pairs = append(pairs, p)
		}
	}
	return pairs, refused
}

// profile returns the export whose headers are all there. A confirmed one goes first, then the one with the most headers.
func (d *dictionary) profile(names []nameForm) *Profile {
	var best *Profile
	for i := range d.Profiles {
		p := &d.Profiles[i]
		all := !slices.ContainsFunc(p.Headers, func(h string) bool {
			return !slices.ContainsFunc(names, func(n nameForm) bool { return n.plain == plainName(h) })
		})
		if all && (best == nil || p.Confirmed && !best.Confirmed || p.Confirmed == best.Confirmed && len(p.Headers) > len(best.Headers)) {
			best = p
		}
	}
	return best
}

// whichColumn is the question which of several columns has a role. The first choice is taken until it is answered: the likeliest name, and of
// two amounts that differ by the tax or by a discount the final one.
func whichColumn(role Role, t Table, columns []int) Notice {
	n := Notice{Check: "which_column", Outcome: Ask, Role: role.ID}
	if with, without, ok := withTax(t, columns); ok && role.Kind == isMoney {
		rest := slices.DeleteFunc(slices.Clone(columns), func(c int) bool { return c == with || c == without })
		n.Check, n.Choices = "tax", choices(t, append([]int{with, without}, rest...))
		n.Text = lang.T("%s lấy theo cột «%s» (đã gồm thuế).", role.name(), t.Columns[with])
		return n
	}
	if less, more, ok := withDiscount(t, columns); ok && role.Kind == isMoney {
		rest := slices.DeleteFunc(slices.Clone(columns), func(c int) bool { return c == less || c == more })
		n.Check, n.Choices = "discount", choices(t, append([]int{less, more}, rest...))
		n.Text = lang.T("%s lấy theo cột «%s» (có vẻ đã trừ giảm giá).", role.name(), t.Columns[less])
		return n
	}
	n.Choices = choices(t, columns)
	var others []string
	for _, c := range n.Choices[1:] {
		others = append(others, lang.T("«%s»", c.Column))
	}
	n.Text = lang.T("%s lấy theo cột «%s». Bảng còn có cột %s.", role.name(), n.Choices[0].Column, strings.Join(others, ", "))
	return n
}

func notWhatItSays(role Role, column string) Notice {
	text := "Cột «%s» phần lớn không phải là chữ nên chưa dùng làm «%s»."
	switch {
	case role.Kind == isDate:
		text = "Cột «%s» phần lớn không phải là ngày nên chưa dùng làm «%s»."
	case numeric(role.Kind):
		text = "Cột «%s» phần lớn không phải là số nên chưa dùng làm «%s»."
	}
	return Notice{Check: "cells_do_not_fit", Outcome: Say, Role: role.ID, Text: lang.T(text, column, role.name())}
}

// name is the name of a role as the dictionary has it, in the language of the app.
func (r Role) name() string { return lang.As("column", r.Name) }

func choices(t Table, columns []int) (out []Choice) {
	for _, c := range columns {
		choice := Choice{Column: t.Columns[c]}
		for _, r := range t.Rows[:min(len(t.Rows), judged)] {
			if c >= len(r) || vacant(r[c]) || len(choice.Samples) == samplesShown {
				continue
			}
			if s := sampleText(r[c]); !slices.Contains(choice.Samples, s) {
				choice.Samples = append(choice.Samples, s)
			}
		}
		out = append(out, choice)
	}
	return out
}

func sampleText(v any) string {
	if f, ok := v.(float64); ok {
		return Plain(f, 2)
	}
	s, _ := v.(string)
	return line(Day(s), 60)
}

// withTax finds two columns of which one is the other with 5, 8 or 10 percent on top, row for row.
func withTax(t Table, columns []int) (with, without int, ok bool) {
	for _, a := range columns {
		for _, b := range columns {
			rows, taxed := 0, 0
			for _, r := range t.Rows[:min(len(t.Rows), judged)] {
				if a == b || a >= len(r) || b >= len(r) {
					continue
				}
				x, okX := number(r[a])
				y, okY := number(r[b])
				if !okX || !okY || y == 0 {
					continue
				}
				rows++
				for _, rate := range []float64{1.05, 1.08, 1.1} {
					if math.Abs(x/y-rate) < 0.002 {
						taxed++
						break
					}
				}
			}
			if rows >= 2 && taxed*10 >= rows*9 {
				return a, b, true
			}
		}
	}
	return 0, 0, false
}

// withDiscount finds two amounts of which one is never more than the other and sometimes less, as after a discount.
func withDiscount(t Table, columns []int) (less, more int, ok bool) {
	for _, a := range columns {
		for _, b := range columns {
			rows, lower, wrong := 0, 0, false
			for _, r := range t.Rows[:min(len(t.Rows), judged)] {
				if a == b || a >= len(r) || b >= len(r) {
					continue
				}
				x, okX := number(r[a])
				y, okY := number(r[b])
				if !okX || !okY {
					continue
				}
				if rows++; x < y {
					lower++
				}
				wrong = wrong || x > y || x < y/2
			}
			if rows >= 3 && lower > 0 && !wrong {
				return a, b, true
			}
		}
	}
	return 0, 0, false
}
