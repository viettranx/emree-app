package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"localai/internal/fashion"
	"localai/internal/files"
	"localai/internal/flow"
	"localai/internal/flow/assist"
	"localai/internal/flow/nodes"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/ocr"
	"localai/internal/parsers"
	"localai/internal/pdf"
)

// openWorkflows goes after everything that its nodes work with.
func (c *Core) openWorkflows(ctx context.Context) error {
	c.behind = &llm.Behind{
		Chosen: c.models.Chosen,
		Yield:  func() bool { return c.settings.Bool("scheduler.chat_interrupts_runs") },
		Hold: func() time.Duration {
			return time.Duration(c.settings.Int("scheduler.chat_hold_seconds")) * time.Second
		},
	}
	c.openReports()
	worker, err := c.newWorker()
	if err != nil {
		return err
	}
	models := c.behind.After(llm.Rested(c.Models, c.breath)) // inside, so that the person does not wait for a rest
	if worker.See != nil {
		worker.See = ocr.With(func() llm.Source { return models })
	}
	if c.nodes, err = flow.NewRegistry(slices.Concat(nodes.Basic(), nodes.WithFiles(worker), nodes.WithPrinter(pdf.Maker{Worker: worker}), nodes.WithTranslation(c.desk.With(models)), nodes.WithSound(c.sounds), nodes.WithPictures(painter{c}, worker), nodes.Tables(), nodes.Reports(c.reports), nodes.WithModels(models))...); err != nil {
		return err
	}
	ready, err := nodes.Ready()
	if err != nil {
		return err
	}
	c.flows, err = flow.Open(ctx, flow.Options{
		Store: c.store, Nodes: c.nodes, Heavy: c.heavy, Emit: c.emit,
		KeepBytes: func() int64 { return int64(c.settings.Int("workflows.keep_gb")) * 1e9 },
		Usual:     func(ctx context.Context, role string) string { return c.models.Chosen(ctx, llm.Role(role)) },
		MinFree:   func() int64 { return int64(c.settings.Int("disk.min_free_gb")) * 1e9 },
	})
	if err != nil {
		return err
	}
	c.assist = assist.New(assist.Options{
		Source: c.first(), Nodes: c.nodes, Ready: ready, Run: c.flows.View,
		Emit:    func(a assist.Answer) { c.emit(assistEvent, a) },
		Steps:   func() int { return c.settings.Int("workflows.assistant_max_steps") },
		Repairs: func() int { return c.settings.Int("workflows.assistant_repairs") },
	})
	return c.flows.Provide(ctx, ready)
}

// WorkflowService keeps workflows and runs them, one after the other in the background.
// Events: workflow.copying while PickFiles copies, workflow.run when a run has another state or went on, workflow.node for each node of it, workflow.asking when it waits for an answer, workflow.assist for what the assistant does.
type WorkflowService struct{ core *Core }

func NewWorkflowService(c *Core) *WorkflowService { return &WorkflowService{c} }

// WorkflowView is a workflow with what the page needs to show, to fill in and to repair it.
type WorkflowView struct {
	Source   string         `json:"source"` // builtin, mine or imported; a builtin one can only be copied
	Base     string         `json:"base"`   // the built-in one that Restore goes back to; empty when there is none, whatever the graph says
	Graph    *flow.Workflow `json:"graph"`
	Form     []FormNode     `json:"form"`
	Results  []ResultNode   `json:"results"`
	Problems []flow.Problem `json:"problems"` // with one that is no warning it cannot run
	Pinned   []string       `json:"pinned"`
}

// FormNode is a node that the person fills in before a run. Settings hold its name, hint and limits, with the defaults filled in.
type FormNode struct {
	Node     string                     `json:"node"`
	Type     string                     `json:"type"` // without the version
	Settings map[string]json.RawMessage `json:"settings"`
	// Endings is not empty for a node that takes files. They are chosen with PickFiles.
	Endings []string `json:"endings"`
	Many    bool     `json:"many"`
	MaxSize int64    `json:"max_size"`
	// Report is the node that makes a report of this file, or empty. Table is the place of the file in its template. Columns tells what was found in the file.
	Report string `json:"report"`
	Table  int    `json:"table"`
}

// ResultNode is a node whose result the person sees.
type ResultNode struct {
	Node string `json:"node"`
	Name string `json:"name"`
}

// StartAnswer has no Run when there are problems to repair first.
type StartAnswer struct {
	Run      string         `json:"run"`
	Problems []flow.Problem `json:"problems"`
}

// ListNodes returns all kinds of nodes with their ports and settings, in the order of the palette.
func (s *WorkflowService) ListNodes() Result[[]flow.Manifest] {
	return with(s.core, "ListNodes", func() ([]flow.Manifest, error) { return s.core.nodes.Manifests(), nil })
}

func (s *WorkflowService) List(ctx context.Context) Result[[]flow.Info] {
	return with(s.core, "List", func() ([]flow.Info, error) { return s.core.flows.List(ctx) })
}

// Get returns the newest version of a workflow, or with rev an earlier one.
func (s *WorkflowService) Get(ctx context.Context, id string, rev int) Result[*WorkflowView] {
	return with(s.core, "Get", func() (*WorkflowView, error) {
		w, err := s.core.flows.Get(ctx, id, rev)
		if err != nil {
			return nil, err
		}
		return s.view(ctx, w)
	})
}

func (s *WorkflowService) view(ctx context.Context, w *flow.Workflow) (*WorkflowView, error) {
	v := &WorkflowView{Graph: w, Form: []FormNode{}, Results: []ResultNode{}}
	list, err := s.core.flows.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range list {
		if i.ID == w.ID {
			v.Source, v.Base = i.Source, i.Base
		}
	}
	if v.Pinned, err = s.core.flows.Pinned(ctx, w.ID); err != nil {
		return nil, err
	}
	_, v.Problems = s.core.nodes.Check(w)
	can := map[string]flow.Can{}
	for _, m := range s.core.nodes.Manifests() {
		can[m.Type] = m.Can
	}
	tables := nodes.ReportFiles(w)
	for _, n := range w.Nodes {
		kind, _, _ := strings.Cut(n.Type, "@")
		raw, ok := s.core.nodes.Settings(n)
		if !ok || n.Disabled != "" {
			continue
		}
		set := flow.Settings(raw)
		if can[kind].Result {
			v.Results = append(v.Results, ResultNode{n.ID, set.Text("name")})
		}
		if can[kind].Form && (kind != "flow.value" || set.On("in_form")) {
			f := FormNode{Node: n.ID, Type: kind, Settings: raw, Endings: []string{}}
			if endings, many, most, ok := nodes.Takes(kind, set, s.core.models.Reads(ctx)); ok {
				f.Endings, f.Many, f.MaxSize = endings, many, most
			}
			if i := slices.IndexFunc(tables, func(t nodes.ReportFile) bool { return t.File == n.ID }); i >= 0 {
				f.Report, f.Table = tables[i].Report, tables[i].Table
			}
			v.Form = append(v.Form, f)
		}
	}
	return v, nil
}

// Create makes an empty workflow.
func (s *WorkflowService) Create(ctx context.Context, name string) Result[*WorkflowView] {
	return s.changed(ctx, "Create", func() (*flow.Workflow, error) {
		return s.core.flows.Create(ctx, &flow.Workflow{Format: flow.Format, Name: strings.TrimSpace(name), Nodes: []flow.Node{}, Edges: []flow.Edge{}}, flow.Mine)
	})
}

// Save stores a graph that came from Get, with changes. It may still have problems. The rev in it must be the newest one.
func (s *WorkflowService) Save(ctx context.Context, graph flow.Workflow) Result[*WorkflowView] {
	return s.changed(ctx, "Save", func() (*flow.Workflow, error) { return s.core.flows.Save(ctx, &graph) })
}

// Copy makes a workflow of the person's own, also from a built-in one. An empty name keeps the old one.
func (s *WorkflowService) Copy(ctx context.Context, id string, name string) Result[*WorkflowView] {
	return s.changed(ctx, "Copy", func() (*flow.Workflow, error) { return s.core.flows.Copy(ctx, id, strings.TrimSpace(name)) })
}

// Restore makes the built-in workflow that this one was made from its newest version. The id, the name and the earlier versions stay.
func (s *WorkflowService) Restore(ctx context.Context, id string) Result[*WorkflowView] {
	return s.changed(ctx, "Restore", func() (*flow.Workflow, error) { return s.core.flows.Restore(ctx, id) })
}

func (s *WorkflowService) changed(ctx context.Context, call string, f func() (*flow.Workflow, error)) Result[*WorkflowView] {
	return with(s.core, call, func() (*WorkflowView, error) {
		w, err := f()
		if err != nil {
			return nil, err
		}
		return s.view(ctx, w)
	})
}

// Delete removes a workflow with its runs and results. Files that were saved in the person's folders stay.
func (s *WorkflowService) Delete(ctx context.Context, id string) Result[bool] {
	return s.do("Delete", func() error { return s.core.flows.Delete(ctx, id) })
}

// Check looks a graph over without storing it.
func (s *WorkflowService) Check(graph flow.Workflow) Result[[]flow.Problem] {
	return with(s.core, "Check", func() ([]flow.Problem, error) {
		_, list := s.core.nodes.Check(&graph)
		return list, nil
	})
}

// Start puts a run of the newest version in the queue. The form holds a value for each FormNode, by its id: a text, a number, a FileRef, a list of FileRef and so on.
func (s *WorkflowService) Start(ctx context.Context, id string, o flow.StartOptions) Result[StartAnswer] {
	return with(s.core, "Start", func() (StartAnswer, error) {
		run, problems, err := s.core.flows.Start(ctx, id, o)
		if errors.Is(err, flow.ErrProblems) {
			err = nil
		}
		return StartAnswer{run, append([]flow.Problem{}, problems...)}, err
	})
}

// Cancel gives a run up. What is finished stays and is used by the next one.
func (s *WorkflowService) Cancel(ctx context.Context, run string) Result[bool] {
	return s.do("Cancel", func() error { return s.core.flows.Cancel(ctx, run) })
}

// Resume goes on with a run that was cut off, or tries again what failed.
func (s *WorkflowService) Resume(ctx context.Context, run string) Result[bool] {
	return s.do("Resume", func() error { return s.core.flows.Resume(ctx, run) })
}

// DeleteRun removes a run, with the results that no other run uses.
func (s *WorkflowService) DeleteRun(ctx context.Context, run string) Result[bool] {
	return s.do("DeleteRun", func() error { return s.core.flows.Remove(ctx, run) })
}

// Runs returns the runs of a workflow, or of all with an empty id, the newest first.
func (s *WorkflowService) Runs(ctx context.Context, id string) Result[[]flow.RunInfo] {
	return with(s.core, "Runs", func() ([]flow.RunInfo, error) { return s.core.flows.Runs(ctx, id) })
}

func (s *WorkflowService) View(ctx context.Context, run string) Result[flow.RunView] {
	return with(s.core, "View", func() (flow.RunView, error) { return s.core.flows.View(ctx, run) })
}

// Outputs returns what a node gave, by port. What a ResultNode shows is at the port "result".
func (s *WorkflowService) Outputs(ctx context.Context, run string, node string) Result[map[string]flow.Value] {
	return with(s.core, "Outputs", func() (map[string]flow.Value, error) { return s.core.flows.Outputs(ctx, run, node) })
}

// Questions returns what a run, or with an empty id any run, wants to know.
func (s *WorkflowService) Questions(ctx context.Context, run string) Result[[]flow.Question] {
	return with(s.core, "Questions", func() ([]flow.Question, error) { return s.core.flows.Questions(ctx, run) })
}

func (s *WorkflowService) Answer(ctx context.Context, run string, node string, item int, r flow.Reply) Result[bool] {
	return s.do("Answer", func() error { return s.core.flows.Answer(ctx, run, node, item, r) })
}

// Pin keeps what a node gave in a run: until Unpin it does not run again.
func (s *WorkflowService) Pin(ctx context.Context, run string, node string) Result[bool] {
	return s.do("Pin", func() error { return s.core.flows.Pin(ctx, run, node) })
}

func (s *WorkflowService) Unpin(ctx context.Context, id string, node string) Result[bool] {
	return s.do("Unpin", func() error { return s.core.flows.Unpin(ctx, id, node) })
}

// Copying is the event workflow.copying: how far the copy of a chosen file is. It comes at the beginning and at the end of each file, and a few times a second between.
type Copying struct {
	Workflow string `json:"workflow"`
	Node     string `json:"node"`
	Name     string `json:"name"`
	File     int    `json:"file"` // from 1 to Files
	Files    int    `json:"files"`
	Done     int64  `json:"done"` // bytes of this file
	Size     int64  `json:"size"`
}

const copyingEvery = 200 * time.Millisecond

// told is a file that says how much of it was read.
type told struct {
	io.Reader
	done int64
	last time.Time
	tell func(done int64)
}

func (t *told) Read(b []byte) (int, error) {
	n, err := t.Reader.Read(b)
	if t.done += int64(n); time.Since(t.last) >= copyingEvery {
		t.last = time.Now()
		t.tell(t.done)
	}
	return n, err
}

// PickFiles opens the system's dialog for a FormNode of a stored workflow and takes copies of the chosen files. Data is empty when the person cancelled.
// The answer goes into the form of Start. A large video takes a while: workflow.copying says how far it is, and cancelling the call stops it.
func (s *WorkflowService) PickFiles(ctx context.Context, id string, node string) Result[[]flow.FileRef] {
	var endings []string
	var most int64
	many := false
	found := with(s.core, "PickFiles", func() (bool, error) {
		w, err := s.core.flows.Get(ctx, id, 0)
		if err != nil {
			return false, err
		}
		for _, n := range w.Nodes {
			if raw, ok := s.core.nodes.Settings(n); ok && n.ID == node {
				if endings, many, most, ok = nodes.Takes(n.Type, raw, s.core.models.Reads(ctx)); ok {
					return true, nil
				}
			}
		}
		return false, flow.ErrNoNode
	})
	if !found.OK {
		return Result[[]flow.FileRef]{Error: found.Error}
	}
	kinds := "*" + strings.Join(endings, ";*")
	var paths []string
	var err error
	if many { // outside the calls that hold the data, because the dialog may stay open for long
		paths, err = s.core.System.PickFiles(lang.T("Chọn các tệp"), lang.T("Các tệp dùng được"), kinds)
	} else {
		var p string
		if p, err = s.core.System.PickFile(lang.T("Chọn tệp"), lang.T("Các tệp dùng được"), kinds); p != "" {
			paths = []string{p}
		}
	}
	return with(s.core, "PickFiles", func() ([]flow.FileRef, error) {
		out := []flow.FileRef{}
		if err != nil {
			return nil, err
		}
		ctx, stop := s.core.whileListening(ctx) // closing the app must not wait for a large copy
		defer stop()
		for i, p := range paths {
			f, err := s.core.take(ctx, p, endings, most, func(done, size int64) {
				s.core.emit("workflow.copying", Copying{id, node, filepath.Base(p), i + 1, len(paths), done, size})
			})
			if err != nil {
				for _, f := range out {
					_ = s.core.flows.Forget(context.WithoutCancel(ctx), f.ID)
				}
				return nil, err
			}
			out = append(out, f)
		}
		return out, nil
	})
}

// take copies a file that was chosen in the system's dialog into the app.
func (c *Core) take(ctx context.Context, path string, endings []string, most int64, tell func(done, size int64)) (flow.FileRef, error) {
	if !slices.Contains(endings, strings.ToLower(filepath.Ext(path))) { // some systems let the person choose anything
		return flow.FileRef{}, flow.Fail("file_kind")
	}
	f, err := files.OpenPicked(path)
	if err != nil {
		return flow.FileRef{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return flow.FileRef{}, files.ErrUnavailable
	}
	if st.Size() > most {
		return flow.FileRef{}, flow.Fail("file_too_big")
	}
	tell(0, st.Size())
	ref, err := c.flows.Import(ctx, filepath.Base(path), &told{Reader: f, last: time.Now(), tell: func(done int64) { tell(min(done, st.Size()), st.Size()) }}, st.Size())
	if err == nil {
		tell(st.Size(), st.Size())
	}
	return ref, err
}

// Thumb returns a small form of a chosen picture as an address that the page can show.
func (s *WorkflowService) Thumb(ctx context.Context, f flow.FileRef) Result[string] {
	return with(s.core, "Thumb", func() (string, error) { return s.core.showPicture(ctx, f, (*parsers.Worker).Thumb) })
}

// ForgetFile drops the copy of a file that was chosen and is not wanted after all.
func (s *WorkflowService) ForgetFile(ctx context.Context, id string) Result[bool] {
	return s.do("ForgetFile", func() error { return s.core.flows.Forget(ctx, id) })
}

// SaveResult asks for a folder and puts the files of a result there. An empty port means "result"; item is the place in a list, and -1 means all. Data are the names the files got, empty when the person cancelled.
func (s *WorkflowService) SaveResult(ctx context.Context, run string, node string, port string, item int) Result[[]string] {
	dir, err := s.core.pick(lang.T("Lưu kết quả vào thư mục"))
	return with(s.core, "SaveResult", func() ([]string, error) {
		names := []string{}
		if err != nil || dir == "" {
			return names, err
		}
		if port == "" {
			port = flow.ResultPort
		}
		out, err := s.core.flows.Outputs(ctx, run, node)
		if err != nil {
			return nil, err
		}
		v := out[port]
		if item >= 0 {
			if !v.List || item >= len(v.Items) {
				return nil, flow.ErrNoResult
			}
			v = v.Items[item]
		}
		list := v.Files()
		if len(list) == 0 {
			return nil, flow.ErrNoResult
		}
		for _, f := range list {
			name, err := s.save(dir, f)
			if err != nil {
				return nil, err
			}
			names = append(names, name)
		}
		return names, nil
	})
}

func (s *WorkflowService) save(dir string, f flow.FileRef) (string, error) {
	from, err := s.core.flows.File(f)
	if err != nil {
		return "", err
	}
	defer from.Close()
	if f.Mark {
		b, err := readPicture(from)
		if err != nil {
			return "", err
		}
		if b, err = fashion.Label(b); err != nil {
			return "", err
		}
		return files.SavePicked(dir, f.Name, bytes.NewReader(b))
	}
	return files.SavePicked(dir, f.Name, from)
}

// Export asks for a folder and writes the workflow there as a file for other people, without files, results or runs. Data is the name of the file, or empty when the person cancelled.
func (s *WorkflowService) Export(ctx context.Context, id string) Result[string] {
	dir, err := s.core.pick(lang.T("Xuất quy trình vào thư mục"))
	return with(s.core, "Export", func() (string, error) {
		if err != nil || dir == "" {
			return "", err
		}
		w, err := s.core.flows.Get(ctx, id, 0)
		if err != nil {
			return "", err
		}
		if err := s.core.packReports(ctx, w); err != nil {
			return "", err
		}
		b, err := flow.Encode(w)
		if err != nil {
			return "", err
		}
		name := strings.NewReplacer("/", "-", `\`, "-").Replace(w.Name)
		if strings.Trim(name, " .") == "" {
			name = lang.T("Quy trình")
		}
		return files.SavePicked(dir, name+".workflow.json", strings.NewReader(string(b)+"\n"))
	})
}

// Import takes in a workflow file that the person chose. It may come from a stranger: it is checked, marked as imported, and runs only when the person starts it. Data is nil when the person cancelled.
func (s *WorkflowService) Import(ctx context.Context) Result[*WorkflowView] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn tệp quy trình"), lang.T("Tệp quy trình"), "*.json")
	}
	return with(s.core, "Import", func() (*WorkflowView, error) {
		if err != nil || path == "" {
			return nil, err
		}
		f, err := files.OpenPicked(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, flow.MaxGraph+1))
		if err != nil {
			return nil, files.ErrUnavailable
		}
		w, err := flow.Decode(b)
		if err != nil {
			return nil, err
		}
		undo, err := s.core.unpackReports(ctx, w)
		if err != nil {
			return nil, err
		}
		if w, err = s.core.flows.Create(ctx, w, flow.Imported); err != nil {
			undo()
			return nil, err
		}
		return s.view(ctx, w)
	})
}

func (s *WorkflowService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}
