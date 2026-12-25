// Package llm is how the rest of the app talks to a language model, whatever engine runs it.
package llm

import (
	"context"
	"encoding/json"
	"errors"
)

// Role is the kind of work a model is chosen for. The catalogue says which model serves a role.
type Role string

const (
	Chat      Role = "chat"
	Translate Role = "translate"
	// Look is Chat in a conversation that has pictures.
	Look Role = "vision"
	// Hear turns speech into text.
	Hear Role = "audio"
	// Read turns the words in a picture into text with their places. Its models do nothing else, and run only on a graphics card.
	Read Role = "ocr"
	// Speech is for models that do nothing but write down recordings. They are not language models and run in an engine of their own.
	Speech Role = "speech"
)

// Message is one turn. Text from files or web pages is data: it goes in a user message, never in a system one.
type Message struct {
	Role    string `json:"role"` // system, user, assistant or tool
	Content string `json:"content"`
	// Pictures are JPEG files that the message is about, in order. Only a model used as Look can read them.
	Pictures [][]byte `json:"-"`
	// Sound is a WAV file that the message is about. Only a model used as Hear can listen to it.
	Sound []byte `json:"-"`
	// Calls are what an assistant asked for, with the Thinking that led to it. A message with the role tool answers the call CallID.
	Calls    []Call `json:"-"`
	Thinking string `json:"-"`
	CallID   string `json:"-"`
}

// Tool is something the app can do for a model.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // a JSON schema
}

// Call is a tool a model wants to use. Args are its own words: they may be anything.
type Call struct {
	ID   string
	Name string
	Args string
}

// Request is one question to the model.
type Request struct {
	Messages    []Message
	MaxTokens   int // longest answer; always set
	Temperature float64
	Think       bool            // let the model think first, if it can
	Schema      json.RawMessage // when set, the engine forces the answer into this JSON schema
	Tools       []Tool
	NoCall      bool // the tools stay in the prompt, but the model must answer now
	MustCall    bool // the engine lets the model write nothing but a call, after its thinking
}

// Piece is a part of an answer as it is written. Only one of them is set.
type Piece struct {
	Text     string
	Thinking string
	Calling  string // the name of a tool, once, when the model begins to write a call
}

// Stop says why the model stopped.
type Stop string

const (
	StopDone   Stop = "done"
	StopLength Stop = "length" // MaxTokens was reached: the answer is cut off
	StopCall   Stop = "call"   // the model waits for the result of its Calls
)

// Answer is the whole answer.
type Answer struct {
	Text         string
	Thinking     string
	Calls        []Call
	Stop         Stop
	PromptTokens int     // the whole prompt, also what the engine still knew
	AnswerTokens int     // with the thinking
	Speed        float64 // tokens written per second; 0 when unknown
}

var (
	// ErrTooLong means the prompt does not fit in the window. Nothing was cut silently.
	ErrTooLong = errors.New("the prompt is longer than the model's window")
	// ErrNoModel means no installed model serves the role.
	ErrNoModel = errors.New("no installed model for this work")
	// ErrNoLook means no installed model can read pictures.
	ErrNoLook = errors.New("no installed model reads pictures")
	// ErrNoEar means no installed model understands speech.
	ErrNoEar = errors.New("no installed model understands speech")
	// ErrNoEngine means the program that runs models is not part of this build.
	ErrNoEngine = errors.New("there is no engine")
	// ErrEngine means the engine did not start, stopped or answered nonsense. Trying again may help.
	ErrEngine = errors.New("the engine failed")
	// ErrNoMemory means the model does not fit in the memory that is free now.
	ErrNoMemory = errors.New("not enough free memory for the model")
)

// Model is a loaded model. Its calls end early with the error of ctx when ctx ends, and the engine then stops working on them.
type Model interface {
	// ID names the exact model and its compression, for caches and history.
	ID() string
	// Window is the number of tokens the engine was really started with.
	Window() int
	// Count returns the number of tokens of the prompt of a request, counted by the model's own tokenizer and with its chat template.
	Count(ctx context.Context, r Request) (int, error)
	// Generate answers. onPiece may be nil; it is called from one goroutine, in order.
	Generate(ctx context.Context, r Request, onPiece func(Piece)) (Answer, error)
}

type preferred struct{}

// Prefer asks a Source for one model by its id. When it is not installed or cannot do the work, the usual one is taken. An empty id changes nothing.
func Prefer(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, preferred{}, id)
}

// Preferred returns what Prefer asked for.
func Preferred(ctx context.Context) string {
	id, _ := ctx.Value(preferred{}).(string)
	return id
}

// Source hands out loaded models.
type Source interface {
	// Use loads the model for a role if needed and keeps it loaded until release is called.
	Use(ctx context.Context, role Role) (m Model, release func(), err error)
}
