// Package agent lets a model work in the folders the person allowed: look, search, read, and change files after the person said yes.
// It can tell the time, which every assistant may ask for.
// It can also search the web and read pages, as far as the person allowed that in the conversation.
// There is no tool that deletes or runs programs, and nothing a model writes or reads can give it a right.
package agent

// StepState says how far one use of a tool is.
type StepState string

const (
	Waiting StepState = "waiting" // for the person to allow it
	Running StepState = "running"
	Done    StepState = "done"
	Failed  StepState = "failed"
	Denied  StepState = "denied"  // the person said no
	Stopped StepState = "stopped" // the answer ended first
)

// The tools.
const (
	ListFolder  = "list_folder"
	SearchFiles = "search_files"
	ReadFile    = "read_file"
	EditFile    = "edit_file"
	CreateFile  = "create_file"
	WebSearch   = "web_search"
	WebRead     = "web_read"
	GetTime     = "get_time"
)

// Reasons why a step on the web asks the person.
const (
	ReasonOff     = "off"          // the web is off in this conversation
	ReasonNewSite = "new_site"     // the website is on no list
	ReasonFiles   = "after_files"  // the words of a search could give away files of the person: some were read, or the words hold the name of one
	ReasonMade    = "made_address" // the address comes from nowhere, so it could hold something out of a file
)

// Site is a page that was found or read.
type Site struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Host  string `json:"host"`
}

// Answer is what the person says to a step that waits.
type Answer string

const (
	No     Answer = "no"
	Once   Answer = "once"
	InChat Answer = "chat" // for the whole conversation; only for steps on the web
)

// Suits says whether an answer may be given to a step with this tool. A change of a file is allowed one by one.
func (a Answer) Suits(tool string) bool {
	return a == No || a == Once || a == InChat && OnWeb(tool)
}

// Step is one use of a tool, as the person sees it.
type Step struct {
	N     int       `json:"n"` // counts from 1 within an answer
	Tool  string    `json:"tool"`
	State StepState `json:"state"`
	Code  string    `json:"code"`  // why it failed: see the codes in tools.go
	Path  string    `json:"path"`  // begins with the name of the folder: "Hợp đồng/2026/a.docx"
	Query string    `json:"query"` // search_files; of web_search the exact words that are sent
	// Lines that were read, or that a change takes away. From is To+1 when lines are only added after To.
	From  int `json:"from"`
	To    int `json:"to"`
	Total int `json:"total"` // lines of the whole file, or how many things were found
	// Detail are the names or places that were found, one on each line. Of get_time it is the moment.
	Detail string `json:"detail"`
	// Before and After are the lines that change. A new file has only After.
	Before string `json:"before"`
	After  string `json:"after"`
	// LosesLook: links, footnotes or bold words inside the changed lines will not stay as they are.
	LosesLook bool `json:"loses_look"`
	// On the web: the page of web_read, why the person is asked, whether only a part of the page was read, and the pages that were found or read.
	URL    string `json:"url"`
	Host   string `json:"host"`
	Reason string `json:"reason"`
	Cut    bool   `json:"cut"`
	Sites  []Site `json:"sites"`
	// Thinking and Text are what the model wrote before this step.
	Thinking string `json:"thinking"`
	Text     string `json:"text"`
}

// Changes says whether a tool changes files.
func Changes(tool string) bool { return tool == EditFile || tool == CreateFile }

// OnFiles says whether a tool looks at folders and files.
func OnFiles(tool string) bool { return tool != GetTime && !OnWeb(tool) }

// OnWeb says whether a tool reaches the internet.
func OnWeb(tool string) bool { return tool == WebSearch || tool == WebRead }
