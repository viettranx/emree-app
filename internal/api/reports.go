package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"localai/internal/files"
	"localai/internal/flow/nodes"
	"localai/internal/lang"
	"localai/internal/pdf"
	"localai/internal/report"
	"localai/internal/reports"
)

// maxTableFile is the most bytes of a table that is read, as everywhere in the app.
const maxTableFile = 50 << 20

var errNotATable = errors.New("only Excel and CSV files are tables")

// tableEndings are the files a report can be made of.
var tableEndings = []string{".xlsx", ".xlsm", ".csv", ".tsv"}

// openReports goes before the workflows, which use its templates.
func (c *Core) openReports() {
	c.reports = reports.New(reports.Options{DB: c.store.DB, Chat: c.first(), Emit: c.emit})
}

// ReportsService makes reports from tables of the person. Files are read where they are and never changed.
// Events: report.remark while a model writes the remark, report.assistant while it changes a draft. A dropped file comes with the event file.dropped.
type ReportsService struct{ core *Core }

func NewReportsService(c *Core) *ReportsService { return &ReportsService{c} }

// Templates returns the library: the templates of the app by area, and those of the person.
func (s *ReportsService) Templates(ctx context.Context) Result[reports.Library] {
	return with(s.core, "Templates", func() (reports.Library, error) { return s.core.reports.Templates(ctx) })
}

// Copy makes a template of the person from another one.
func (s *ReportsService) Copy(ctx context.Context, id string) Result[reports.Card] {
	return with(s.core, "Copy", func() (reports.Card, error) { return s.core.reports.Copy(ctx, id) })
}

func (s *ReportsService) Rename(ctx context.Context, id, name string) Result[reports.Card] {
	return with(s.core, "Rename", func() (reports.Card, error) { return s.core.reports.Rename(ctx, id, name) })
}

func (s *ReportsService) Delete(ctx context.Context, id string) Result[bool] {
	return s.do("Delete", func() error { return s.core.reports.Delete(ctx, id) })
}

// Restore makes a copy like the template of the app it came from. Its name stays.
func (s *ReportsService) Restore(ctx context.Context, id string) Result[reports.Card] {
	return with(s.core, "Restore", func() (reports.Card, error) { return s.core.reports.Restore(ctx, id) })
}

// Export writes a template into a folder the person chooses. Data is the name of the file, or empty when the person cancelled.
func (s *ReportsService) Export(ctx context.Context, id string) Result[string] {
	return s.core.save("Export", lang.T("Xuất mẫu báo cáo vào thư mục"), func() (string, []byte, error) { return s.core.reports.Export(ctx, id) })
}

// Import keeps a template from a file the person chooses. A file with a mistake is refused as a whole. Data is nil when the person cancelled.
func (s *ReportsService) Import(ctx context.Context) Result[*reports.Card] {
	path, err := s.ask(lang.T("Chọn tệp mẫu báo cáo"), lang.T("Tệp mẫu báo cáo"), "*.json")
	return with(s.core, "Import", func() (*reports.Card, error) {
		if err != nil || path == "" {
			return nil, err
		}
		b, err := readPicked(path, report.MaxTemplate)
		if err != nil {
			return nil, err
		}
		c, err := s.core.reports.Import(ctx, b)
		if err != nil {
			return nil, err
		}
		return &c, nil
	})
}

// Pick asks for an Excel or CSV file and opens it with a template. Data is nil when the person cancelled.
func (s *ReportsService) Pick(ctx context.Context, template string) Result[*reports.Opened] {
	path, err := s.ask(lang.T("Chọn tệp Excel hoặc CSV"), lang.T("Tệp Excel hoặc CSV"), "*"+strings.Join(tableEndings, ";*"))
	return with(s.core, "Pick", func() (*reports.Opened, error) {
		if err != nil || path == "" {
			return nil, err
		}
		return s.open(ctx, path, func(name string, sheets []reports.Sheet) (reports.Opened, error) {
			return s.core.reports.Open(ctx, template, name, sheets)
		})
	})
}

// Take opens a file that was dropped on the window. Dropped is the token of the event file.dropped, never a path.
func (s *ReportsService) Take(ctx context.Context, template, dropped string) Result[*reports.Opened] {
	return with(s.core, "Take", func() (*reports.Opened, error) {
		path, err := s.core.takeDropped(dropped)
		if err != nil {
			return nil, err
		}
		return s.open(ctx, path, func(name string, sheets []reports.Sheet) (reports.Opened, error) {
			return s.core.reports.Open(ctx, template, name, sheets)
		})
	})
}

// PickMore asks for a file for a second table of an open report. Table is the id of one in Opened.tables. A file there before gives way. Data is nil when the person cancelled.
func (s *ReportsService) PickMore(ctx context.Context, session, table string) Result[*reports.Opened] {
	path, err := s.ask(lang.T("Chọn tệp Excel hoặc CSV"), lang.T("Tệp Excel hoặc CSV"), "*"+strings.Join(tableEndings, ";*"))
	return with(s.core, "PickMore", func() (*reports.Opened, error) {
		if err != nil || path == "" {
			return nil, err
		}
		return s.open(ctx, path, func(name string, sheets []reports.Sheet) (reports.Opened, error) {
			return s.core.reports.Add(ctx, session, table, name, sheets)
		})
	})
}

// TakeMore is PickMore for a file that was dropped on the window.
func (s *ReportsService) TakeMore(ctx context.Context, session, table, dropped string) Result[*reports.Opened] {
	return with(s.core, "TakeMore", func() (*reports.Opened, error) {
		path, err := s.core.takeDropped(dropped)
		if err != nil {
			return nil, err
		}
		return s.open(ctx, path, func(name string, sheets []reports.Sheet) (reports.Opened, error) {
			return s.core.reports.Add(ctx, session, table, name, sheets)
		})
	})
}

// DropMore leaves a second table out of an open report.
func (s *ReportsService) DropMore(ctx context.Context, session, table string) Result[reports.Opened] {
	return with(s.core, "DropMore", func() (reports.Opened, error) { return s.core.reports.Remove(ctx, session, table) })
}

func (s *ReportsService) open(ctx context.Context, path string, use func(name string, sheets []reports.Sheet) (reports.Opened, error)) (*reports.Opened, error) {
	name := filepath.Base(path)
	known := false
	for _, e := range tableEndings {
		known = known || strings.EqualFold(filepath.Ext(name), e)
	}
	if !known {
		return nil, errNotATable
	}
	b, err := readPicked(path, maxTableFile)
	if err != nil {
		return nil, err
	}
	worker, err := s.core.newWorker()
	if err != nil {
		return nil, err
	}
	tables, err := nodes.ReadTables(ctx, worker, name, b)
	if err != nil {
		return nil, err
	}
	sheets := make([]reports.Sheet, len(tables))
	for i, t := range tables {
		sheets[i] = reports.Sheet{Name: t.Name, Table: report.Table{Columns: t.Columns, Rows: t.Rows}}
	}
	o, err := use(name, sheets)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// Sample opens a template with invented data.
func (s *ReportsService) Sample(ctx context.Context, template string) Result[reports.Opened] {
	return with(s.core, "Sample", func() (reports.Opened, error) { return s.core.reports.Sample(ctx, template) })
}

// Switch looks at the same open file with another template. The session stays, its drafts end. Invented data is refused.
func (s *ReportsService) Switch(ctx context.Context, session, template string) Result[reports.Opened] {
	return with(s.core, "Switch", func() (reports.Opened, error) { return s.core.reports.Switch(ctx, session, template) })
}

// Assign says what the columns of a table mean. Table is an id in Opened.tables, and empty for the main one. Columns are role to column, or to nothing when it is not to be used. Remember keeps it for the next file with the same columns.
func (s *ReportsService) Assign(ctx context.Context, session, table string, columns map[string]string, remember bool) Result[reports.Opened] {
	return with(s.core, "Assign", func() (reports.Opened, error) { return s.core.reports.Assign(ctx, session, table, columns, remember) })
}

// Guess lets the model in the computer say what columns with unusual names could be, and waits for it. Table is as for Assign. Nothing changes until the page sends what the person agreed to with Assign.
func (s *ReportsService) Guess(ctx context.Context, session, table string) Result[[]reports.Guessed] {
	return with(s.core, "Guess", func() ([]reports.Guessed, error) { return s.core.reports.Guess(ctx, session, table) })
}

// View makes the report for a choice of period and filters.
func (s *ReportsService) View(ctx context.Context, session string, q reports.Query) Result[reports.Page] {
	return with(s.core, "View", func() (reports.Page, error) { return s.core.reports.View(ctx, session, q) })
}

// WriteRemark lets the model write the remark in the background. The next View of the same choice has it.
func (s *ReportsService) WriteRemark(session string, q reports.Query) Result[bool] {
	return s.do("WriteRemark", func() error { return s.core.reports.WriteRemark(session, q) })
}

func (s *ReportsService) StopRemark(session string) Result[bool] {
	return s.do("StopRemark", func() error { return s.core.reports.StopRemark(session) })
}

// Save writes the report as an HTML file into a folder the person chooses. Data is the name of the file, or empty when the person cancelled.
func (s *ReportsService) Save(ctx context.Context, session string, q reports.Query) Result[string] {
	return s.core.save("Save", lang.T("Lưu báo cáo vào thư mục"), func() (string, []byte, error) { return s.core.reports.File(ctx, session, q, false) })
}

// Print is Save for a PDF file.
func (s *ReportsService) Print(ctx context.Context, session string, q reports.Query) Result[string] {
	return s.core.save("Print", lang.T("Lưu tệp PDF vào thư mục"), func() (string, []byte, error) {
		name, page, err := s.core.reports.File(ctx, session, q, true)
		if err != nil {
			return "", nil, err
		}
		worker, err := s.core.newWorker()
		if err != nil {
			return "", nil, err
		}
		b, err := pdf.Maker{Worker: worker}.PDF(ctx, name, page)
		return strings.TrimSuffix(name, ".html") + ".pdf", b, err
	})
}

// Close forgets a table.
func (s *ReportsService) Close(session string) Result[bool] {
	return s.do("Close", func() error { s.core.reports.CloseSession(session); return nil })
}

// Draft begins to change a template, on the table of a session or on invented data when that is empty. A template of the app becomes a copy when the draft is kept.
func (s *ReportsService) Draft(ctx context.Context, template, session string) Result[reports.Draft] {
	return with(s.core, "Draft", func() (reports.Draft, error) { return s.core.reports.Draft(ctx, template, session) })
}

// Current returns a draft as it is now. After report.assistant says "done" it has the proposal.
func (s *ReportsService) Current(draft string) Result[reports.Draft] {
	return with(s.core, "Current", func() (reports.Draft, error) { return s.core.reports.Current(draft) })
}

// Change makes one checked change.
func (s *ReportsService) Change(draft string, change report.Change) Result[reports.Draft] {
	return with(s.core, "Change", func() (reports.Draft, error) { return s.core.reports.Change(draft, change) })
}

func (s *ReportsService) Undo(draft string) Result[reports.Draft] {
	return with(s.core, "Undo", func() (reports.Draft, error) { return s.core.reports.Undo(draft) })
}

// KeepDraft stores the template and ends the draft.
func (s *ReportsService) KeepDraft(ctx context.Context, draft string) Result[reports.Card] {
	return with(s.core, "KeepDraft", func() (reports.Card, error) { return s.core.reports.Keep(ctx, draft) })
}

func (s *ReportsService) DropDraft(draft string) Result[bool] {
	return s.do("DropDraft", func() error { s.core.reports.Drop(draft); return nil })
}

// Ask lets the assistant change a draft in the background. What it did is only shown until Accept.
// Block is the one that is selected, and may be empty.
func (s *ReportsService) Ask(draft, block, text string) Result[bool] {
	return s.do("Ask", func() error { return s.core.reports.Ask(draft, block, text) })
}

func (s *ReportsService) StopAsk(draft string) Result[bool] {
	return s.do("StopAsk", func() error { return s.core.reports.StopAsk(draft) })
}

// Accept keeps what the assistant changed, or gives it up.
func (s *ReportsService) Accept(draft string, keep bool) Result[reports.Draft] {
	return with(s.core, "Accept", func() (reports.Draft, error) { return s.core.reports.Accept(draft, keep) })
}

func (s *ReportsService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}

// ask opens the system's dialog. It runs outside the calls that hold the data, because the dialog may stay open for long.
func (s *ReportsService) ask(title, kind, endings string) (string, error) {
	if s.core.problem() != nil {
		return "", nil // the call that follows says why
	}
	return s.core.System.PickFile(title, kind, endings)
}

// save asks for a folder and writes what f makes there. Data is the name of the file, or empty when the person cancelled.
func (c *Core) save(call, title string, f func() (string, []byte, error)) Result[string] {
	dir, err := c.pick(title)
	return with(c, call, func() (string, error) {
		if err != nil || dir == "" {
			return "", err
		}
		name, b, err := f()
		if err != nil {
			return "", err
		}
		return files.SavePicked(dir, name, bytes.NewReader(b))
	})
}

// readPicked reads a file the person chose. A byte more than allowed is kept, so that whoever reads it can say that it is too big.
func readPicked(path string, most int64) ([]byte, error) {
	f, err := files.OpenPicked(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return nil, files.ErrUnavailable
	}
	return b, nil
}
