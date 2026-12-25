package nodes

import (
	"context"
	"path"
	"strings"

	"localai/internal/flow"
)

// Printer makes a PDF of a file, whose kind its name tells.
type Printer interface {
	PDF(ctx context.Context, name string, file []byte) ([]byte, error)
}

// WithPrinter returns the node that makes PDF files.
func WithPrinter(p Printer) []flow.Definition { return []flow.Definition{docPDF(p)} }

func docPDF(p Printer) flow.Definition {
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "doc.pdf", Icon: "file-text", Title: "Chuyển sang PDF", About: "Word, trang web (HTML), tệp chữ thành PDF khổ A4",
			Inputs:  one("f", "Tệp", flow.File),
			Outputs: []flow.Output{{ID: "f", Title: "Tệp PDF", Kind: flow.File}}}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			f, b, err := c.Open(c.In["f"])
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(path.Ext(f.Name), ".pdf") {
				return out("f", c.In["f"]), nil
			}
			made, err := p.PDF(ctx, f.Name, b)
			if err != nil {
				return nil, told(err)
			}
			return saved(c, "f", strings.TrimSuffix(f.Name, path.Ext(f.Name)), ".pdf", made)
		},
	}
}
