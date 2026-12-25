package flow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"localai/internal/lang"
)

// fill puts together what one call gets. A gap means that something it needs is missing.
func (p *pass) fill(s *step, i int, ins []arrived) (*Call, Gap, *Failure) {
	c := &Call{node: s.ID, Settings: Settings{}, In: map[string]Value{}, From: map[string][]string{}, Form: p.o.Form[s.ID]}
	for id, raw := range s.settings {
		c.Settings[id] = raw
	}
	var gap Gap
	for _, a := range ins {
		v, from := a.v, a.from
		if a.mapped {
			v = v.Items[i]
		}
		if v.has(GapAsking) {
			return nil, GapAsking, nil
		}
		if there := v.compact(); !a.port.Gaps || a.port.Some && there.Gap != "" {
			v = there
		}
		if v.Gap != "" {
			if !a.optional() || v.Gap == GapFailed {
				gap = worse(gap, v.Gap)
			}
			continue
		}
		if v.longest() > MaxItems {
			return nil, "", Fail("list_too_long", "max", strconv.Itoa(MaxItems))
		}
		if a.set != nil {
			raw := v.Data
			if a.set.Control == CtlPrompt {
				raw = must([]Segment{{Text: v.Text()}})
			}
			if list, ok := a.set.wired(v.Text()); ok {
				raw = list
			}
			for _, o := range a.set.choices() { // a person who chooses in a form picks the title
				if v.Kind == Text && lang.Same(o.Title, v.Text()) {
					raw = must(o.ID)
				}
			}
			if bad := a.set.check(raw); bad != nil {
				return nil, "", bad
			}
			if a.set.Required && empty(raw) {
				return nil, "", Fail("setting_missing", "node", s.title(), "port", lang.T(a.set.Title))
			}
			c.Settings[a.id] = raw
			continue
		}
		c.In[a.id] = v
		if a.port.Named {
			for a.mapped && len(from) < len(v.Items) {
				from = append(from, a.from[0])
			}
			c.From[a.id] = from
		}
	}
	if gap != "" {
		return nil, gap, nil
	}
	p.auto(s, c, i)
	return c, "", nil
}

// auto writes out what the app fills into texts. That makes it a part of the hash: tomorrow's date gives another result.
func (p *pass) auto(s *step, c *Call, i int) {
	for _, x := range s.def.Settings {
		if x.Body != nil {
			if text := x.Body(c.Settings.Text(x.ID)); text != "" {
				c.Settings[x.ID+"_body"] = must(text)
			}
		}
		if x.Control != CtlPrompt {
			continue
		}
		list, changed := c.Settings.Segments(x.ID), false
		for n, g := range list {
			if g.Auto == "" {
				continue
			}
			day := p.info.CreatedAt // the same in every pass, also when the run goes on tomorrow
			list[n], changed = Segment{Text: map[string]string{"date": lang.Day(day), "month": lang.Month(day), "index": strconv.Itoa(i + 1)}[g.Auto]}, true
		}
		if changed {
			c.Settings[x.ID] = must(list)
		}
	}
}

// hash names the result of a call: the same node with the same settings, inputs and model gives the same result, in any workflow.
func (p *pass) hash(ctx context.Context, s *step, c *Call) string {
	scope := ""
	if s.def.Can.Asks { // a yes counts only for the place where it was given
		scope = p.info.Workflow + "/" + s.ID
	}
	model := ""
	if s.def.Can.Role != "" && c.Settings.Text("model") == "" { // one that was picked by hand is in the settings
		model = p.e.o.Usual(ctx, s.def.Can.Role)
	}
	english := "" // the instructions for a model differ, so what one gave is not the result of the other
	if lang.IsEnglish() && !s.def.Can.Asks {
		english = lang.Code()
	}
	h := sha256.New()
	_ = json.NewEncoder(h).Encode(struct { // cannot fail: everything in it was decoded before
		Type     string
		Version  int
		Settings Settings
		In       map[string]Value
		From     map[string][]string
		Form     json.RawMessage
		Scope    string
		Model    string `json:",omitempty"`
		Lang     string `json:",omitempty"`
	}{s.def.Type, s.def.Version, c.Settings, c.In, c.From, c.Form, scope, model, english})
	return hex.EncodeToString(h.Sum(nil))
}
