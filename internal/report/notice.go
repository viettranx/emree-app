package report

// What a check does when it finds something.
const (
	Say  = "say"  // the number stands, and the page says what was done
	Ask  = "ask"  // several answers are possible: one was taken, and the choices are here for a screen that asks
	Hide = "hide" // the number would be wrong, so it is left out, and the page says why
)

// Notice is one thing a check found in a table: a number that would look right and be wrong.
type Notice struct {
	Check   string   `json:"check"`
	Outcome string   `json:"outcome"`
	Table   string   `json:"table,omitempty"`
	Role    string   `json:"role,omitempty"`
	Text    string   `json:"text"`
	Choices []Choice `json:"choices,omitempty"` // the first one was taken
}

// Choice is a column that may be meant, with a few of its values.
type Choice struct {
	Column  string   `json:"column"`
	Samples []string `json:"samples,omitempty"`
}

const samplesShown = 3

// Explained is how a number on the page is computed.
type Explained struct {
	Name  string `json:"name"`
	About string `json:"about"`
}
