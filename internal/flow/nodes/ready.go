package nodes

import (
	"embed"
	"fmt"

	"localai/internal/flow"
)

//go:embed ready/*.json
var readyFiles embed.FS

// Ready returns the workflows that come with the app, in the order of the list.
func Ready() ([]*flow.Workflow, error) {
	var out []*flow.Workflow
	for _, id := range []string{
		"meeting-minutes", "summarize-documents", "translate-documents", "compare-documents", "cv-to-table", "files-to-pdf",
		"sales-report", "debt-report", "cash-report", "work-report", "documents-to-table", "match-two-tables",
		"customer-feedback", "post-for-channels", "post-with-picture", "edit-many-pictures", "outfit-clips", "video-subtitles",
	} {
		b, err := readyFiles.ReadFile("ready/" + id + ".json")
		if err != nil {
			return nil, err
		}
		w, err := flow.Decode(b)
		if err != nil {
			return nil, fmt.Errorf("the workflow %s: %w", id, err)
		}
		out = append(out, w)
	}
	return out, nil
}
