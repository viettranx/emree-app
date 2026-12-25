package api

import (
	"localai/internal/flow/assist"
)

// AskAssistant starts an answer about a workflow and returns its id. The answer comes with the event workflow.assist, which carries an assist.Answer.
// One answer is made at a time: a new question stops the one before.
func (s *WorkflowService) AskAssistant(q assist.Question) Result[string] {
	return with(s.core, "AskAssistant", func() (string, error) { return s.core.assist.Ask(q) })
}

// StopAssistant ends an answer. It is no error when it ended by itself.
func (s *WorkflowService) StopAssistant(id string) Result[bool] {
	return s.do("StopAssistant", func() error { s.core.assist.Stop(id); return nil })
}

// AssistantAnswer returns the newest answer about a workflow, or null, for a page that is opened again.
func (s *WorkflowService) AssistantAnswer(workflow string) Result[*assist.Answer] {
	return with(s.core, "AssistantAnswer", func() (*assist.Answer, error) { return s.core.assist.Newest(workflow), nil })
}
