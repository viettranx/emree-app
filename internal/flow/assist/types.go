// Package assist lets a chat model explain, repair and change a workflow for the person.
// It works on a draft. Nothing here stores a workflow, runs one, chooses a file or a folder, or gives a right: the person sees the changes and takes them or not.
package assist

import (
	"encoding/json"

	"localai/internal/flow"
)

// Turn is an earlier message of this conversation.
type Turn struct {
	Person bool   `json:"person"` // the person wrote it, not the assistant
	Text   string `json:"text"`
}

// Question is what the person asks for.
type Question struct {
	Graph flow.Workflow `json:"graph"` // as it is on the canvas now
	Turns []Turn        `json:"turns"` // what was said before, oldest first
	Text  string        `json:"text"`
	About []string      `json:"about"` // the nodes the person chose
	Run   string        `json:"run"`   // the run that is shown on the canvas, to explain its errors; may be empty
}

// State says how far an answer is.
type State string

const (
	Working State = "working"
	Done    State = "done"
	Failed  State = "failed"  // see Failure; the draft is gone
	Stopped State = "stopped" // by the person; the draft is gone
)

// Step is one thing the assistant did, as the person sees it.
type Step struct {
	N     int    `json:"n"`     // counts from 1
	Tool  string `json:"tool"`  // find, start_from, add, remove, connect, disconnect, change, rename, check
	State string `json:"state"` // running, done or failed
	Name  string `json:"name"`  // the title of the node, or the words it looked for
	To    string `json:"to"`    // connect and disconnect: the title of the other node
}

// Change is a difference between the workflow and the draft. It is found by comparing the two, never taken from the model's words.
type Change struct {
	Kind string `json:"kind"` // add, change, remove; rename for the workflow itself
	Node string `json:"node"` // empty for rename
	Name string `json:"name"` // the title of the node now, or before when it is removed
	// Settings that differ, for change and add. Wires of other nodes that only follow an added or removed node are not listed.
	Settings []Difference `json:"settings"`
	// Wired: the inputs of a node that stays get something else.
	Wired bool `json:"wired"`
}

// Difference is a setting before and after. The values are as in the graph, null when there was none.
type Difference struct {
	Setting string          `json:"setting"` // its id, or "title" for the name of the node
	Title   string          `json:"title_vi"`
	Before  json.RawMessage `json:"before"`
	After   json.RawMessage `json:"after"`
}

// Choice is a short answer the person can press instead of typing.
type Choice struct {
	Text string `json:"text"`
	Hint string `json:"hint"`
}

// Failure is an expected error.
type Failure struct {
	Code    string `json:"code"` // no_model, too_long, too_much, engine, unexpected
	Message string `json:"message_vi"`
}

// Answer is all that is known about an answer. Each event brings the whole of it, so a page that missed one loses nothing.
type Answer struct {
	ID       string `json:"id"`
	Workflow string `json:"workflow"`
	N        int    `json:"n"` // counts the events of this answer; a lower one that comes later is old
	State    State  `json:"state"`
	Model    string `json:"model"` // the id of the model that answers, once it is known
	Steps    []Step `json:"steps"`
	Text     string `json:"text"` // grows while the model writes
	// Choices are there when the assistant asked something. The next Question then carries what the person pressed or typed.
	Choices []Choice `json:"choices"`
	// Draft is the changed workflow, while it is worked on and when it is done. Null when nothing changed.
	Draft    *flow.Workflow `json:"draft"`
	Changes  []Change       `json:"changes"`
	Problems []flow.Problem `json:"problems"` // of the draft: what is left for the person, such as choosing a folder
	Failure  *Failure       `json:"failure"`
}
