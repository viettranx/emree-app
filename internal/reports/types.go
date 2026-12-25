// Package reports keeps report templates, opens tables with them, and makes the pages. Code computes every number; a model only writes sentences about them or picks from listed choices.
package reports

import "localai/internal/report"

// Library is every template there is.
type Library struct {
	Areas []Area `json:"areas"`
	Mine  []Card `json:"mine"`
}

type Area struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Templates []Card `json:"templates"`
}

// Card is what the library shows of a template.
type Card struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	About       string   `json:"about"`
	Icon        string   `json:"icon"`
	Area        string   `json:"area"`
	Needs       []string `json:"needs"`
	Wants       []string `json:"wants"`
	Source      string   `json:"source"` // builtin, mine or imported
	Base        string   `json:"base"`
	BaseName    string   `json:"baseName"`
	BaseChanged bool     `json:"baseChanged"` // the app has a newer one than this was made from
	News        []string `json:"news"`        // the blocks that are new in it
}

// Opened is a table that was read, and what its columns seem to mean.
type Opened struct {
	Session  string      `json:"session"`
	Template Card        `json:"template"`
	File     string      `json:"file"`
	Rows     int         `json:"rows"`
	From     string      `json:"from"` // 2026-12-01
	To       string      `json:"to"`
	Sample   bool        `json:"sample"`
	Tables   []TableNeed `json:"tables"`
	Columns  []Column    `json:"columns"`
	Roles    []Role      `json:"roles"`
	Ask      []Question  `json:"ask"`
	Missing  []Named     `json:"missing"`
	Instead  []Instead   `json:"instead"`
	Ready    bool        `json:"ready"`
}

// TableNeed is a table of the template. The first one is the main table, about which Opened says the same as here.
type TableNeed struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	About    string     `json:"about"`
	Optional bool       `json:"optional"`
	Filled   bool       `json:"filled"`
	Added    bool       `json:"added"` // from a file of its own
	File     string     `json:"file"`
	Sheet    string     `json:"sheet"`
	Rows     int        `json:"rows"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Columns  []Column   `json:"columns"`
	Roles    []Role     `json:"roles"`
	Ask      []Question `json:"ask"`
	Missing  []Named    `json:"missing"`
	Unknown  []string   `json:"unknown"` // columns whose names the app does not know
	Ready    bool       `json:"ready"`   // filled, and nothing to ask or missing
	// Said is what the person chose, now or for an earlier file like this: role to column, or to nothing.
	Said map[string]string `json:"said"`
}

type Column struct {
	Name    string   `json:"name"`
	Samples []string `json:"samples"`
}

type Role struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Needed bool   `json:"needed"`
	Column string `json:"column"`
	Sample string `json:"sample"`
}

// Question is a role that several columns could have.
type Question struct {
	Role    string   `json:"role"`
	Name    string   `json:"name"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Column  string   `json:"column"`
	Hint    string   `json:"hint"`
	Samples []Sample `json:"samples"`
	Best    bool     `json:"best"`
}

// Sample is a value of a column with the name of the row it stands in.
type Sample struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Guessed is what a model thinks a column could be. It counts for nothing until the person says so.
type Guessed struct {
	Role    string   `json:"role"`
	Name    string   `json:"name"`
	Column  string   `json:"column"`
	Samples []string `json:"samples"`
}

type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Instead is another template for a table that lacks something. Fits is false for the one that takes every table.
type Instead struct {
	Template Card     `json:"template"`
	Fits     bool     `json:"fits"`
	Has      []string `json:"has"`
}

// Query says which report of an open table is wanted. What is empty is as the template says.
type Query struct {
	Period  string              `json:"period"`
	From    string              `json:"from"`
	To      string              `json:"to"`
	Compare string              `json:"compare"`
	Where   map[string][]string `json:"where"`
	Detail  bool                `json:"detail"`
	Dark    bool                `json:"dark"`
	Draft   string              `json:"draft"`
}

// Page is a finished report with everything the bar above it offers.
type Page struct {
	HTML       string      `json:"html"`
	Title      string      `json:"title"`
	File       string      `json:"file"`
	Periods    []Period    `json:"periods"`
	Period     string      `json:"period"`
	Compares   []Compare   `json:"compares"`
	Compare    string      `json:"compare"`
	Dimensions []Dimension `json:"dimensions"`
	Notes      []Note      `json:"notes"`
	Remark     string      `json:"remark"` // none or ready
	Empty      *Empty      `json:"empty"`
	Size       int         `json:"size"` // bytes of the file it would be saved as
	Large      bool        `json:"large"`
}

type Period struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Range string `json:"range"`
}

type Compare struct {
	Period
	None bool `json:"none"` // the table has no rows for it
}

type Dimension struct {
	Role   string   `json:"role"`
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type Note struct {
	Text string `json:"text"`
	Tone string `json:"tone"` // warn or neutral
}

// Empty says why there is nothing to show, and where there is something.
type Empty struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	First   string    `json:"first"`
	Last    string    `json:"last"`
	Nearest []Nearest `json:"nearest"`
}

type Nearest struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Draft is a template that is being changed.
type Draft struct {
	ID       string             `json:"id"`
	Template Card               `json:"template"`
	Changed  bool               `json:"changed"`
	Blocks   []report.Outline   `json:"blocks"`
	Metrics  []report.Choosable `json:"metrics"`
	Roles    []Named            `json:"roles"`
	Grains   []string           `json:"grains"`
	Tops     []int              `json:"tops"`
	Period   string             `json:"period"`
	Accent   string             `json:"accent"`
	Accents  []string           `json:"accents"`
	Filters  []string           `json:"filters"`
	Switch   string             `json:"switch"`
	Proposal *Proposal          `json:"proposal"`
	CanUndo  bool               `json:"canUndo"`
}

// Proposal is what the assistant changed and the person has not decided about.
type Proposal struct {
	Text    string   `json:"text"`
	Changes []string `json:"changes"`
}

// RemarkEvent and AssistantEvent tell the page how a model is getting on.
type RemarkEvent struct {
	Session string `json:"session"`
	State   string `json:"state"` // writing, done or failed
	Code    string `json:"code"`
}

type AssistantEvent struct {
	Draft string `json:"draft"`
	State string `json:"state"` // working, done or failed
	Text  string `json:"text"`
	Code  string `json:"code"`
}
