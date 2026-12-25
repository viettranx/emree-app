// Package parsers turns a file into blocks of text, and puts changed text back into a copy of the file.
// Files are untrusted: the app calls it through a Worker, which does the reading in a separate process.
package parsers

import (
	"path"
	"strings"
	"time"
)

// Format is a kind of file.
type Format string

const (
	TXT  Format = "txt"
	MD   Format = "md"
	DOCX Format = "docx"
	// These are only read as text, with Worker.Plain.
	PDF  Format = "pdf"
	XLSX Format = "xlsx"
	// Of a table with text cells a model gets what is in it, and only the rows of a short one. A web page becomes Markdown.
	CSVTable Format = "csv"
	HTML     Format = "html"
)

// ReadableFormat tells the format of a file whose text can be read, from its name. FormatOf has only those that can also be written.
func ReadableFormat(name string) (Format, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		return PDF, nil
	case ".xlsx", ".xlsm":
		return XLSX, nil
	case ".csv", ".tsv":
		return CSVTable, nil
	case ".html", ".htm":
		return HTML, nil
	}
	if IsPicture(name) {
		return Picture, nil // only the words in it
	}
	return FormatOf(name)
}

// FormatOf tells the format from a file name.
func FormatOf(name string) (Format, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".txt":
		return TXT, nil
	case ".md", ".markdown":
		return MD, nil
	case ".docx":
		return DOCX, nil
	}
	return "", &Error{Code: CodeFormat}
}

// Kind says what a block is in the document.
type Kind string

const (
	Paragraph Kind = "paragraph"
	Heading   Kind = "heading"
	ListItem  Kind = "list"
	Cell      Kind = "cell"
)

// Document is the text of a file in reading order. Reading the same file again gives the same blocks, so a block's place in the list is its address.
type Document struct {
	Format   Format  `json:"format"`
	Encoding string  `json:"encoding,omitempty"` // of text files
	Blocks   []Block `json:"blocks"`
	Notes    []Note  `json:"notes,omitempty"`
}

// Block is one paragraph, heading, list item or table cell that has text.
type Block struct {
	Kind   Kind    `json:"kind"`
	Part   string  `json:"part,omitempty"` // DOCX: the file inside the package, for example the footnotes
	Pieces []Piece `json:"pieces"`
}

// Text is the block without formatting. Things that are not text become a space.
func (b Block) Text() string { return Plain(b.Pieces) }

// Piece is a stretch of text with one formatting. Mark 0 is the formatting most of the block has.
// An atom is something that must stay as it is: a footnote number, a picture, a field, code. Text is then only what it looks like, or empty.
type Piece struct {
	Text string `json:"text"`
	Mark int    `json:"mark,omitempty"`
	Atom bool   `json:"atom,omitempty"`
	Link bool   `json:"link,omitempty"` // the words of a link; its address is lost if the mark is lost
}

// Plain joins the text of pieces.
func Plain(pieces []Piece) string {
	var b strings.Builder
	for _, p := range pieces {
		switch {
		case !p.Atom:
			b.WriteString(p.Text)
		case strings.TrimSpace(p.Text) == "":
			b.WriteByte(' ')
		default:
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// Note is something the person should know about how a file was read.
type Note struct {
	Code  string `json:"code"`
	Value string `json:"value,omitempty"`
}

const (
	NotePartUnread  = "part_unread"  // Value: the part of the DOCX that could not be read and stays as it is
	NoteHTMLSkipped = "html_skipped" // Markdown: blocks of HTML stay as they are
	// Value: how many paragraphs. In the translated file, bookmarks and comment marks inside a paragraph go to its start or end,
	// and text that was removed with "track changes" goes to its end.
	NoteBookmarks = "bookmarks_moved"
	NoteDeletions = "deletions_moved"
	NoteNotRead   = "part_not_translated" // Value: comments, diagrams or charts; they stay as they are
)

// Mode says which file to write.
type Mode string

const (
	Translated Mode = "translated"
	Bilingual  Mode = "bilingual" // the new text under each original paragraph
	Edited     Mode = "edited"    // DOCX: single paragraphs changed, added or taken away
)

// Change is the new text of a block. Failed marks a block that has none; its original text stays.
type Change struct {
	Block  int     `json:"block"`
	Pieces []Piece `json:"pieces,omitempty"`
	Failed bool    `json:"failed,omitempty"`
	// Only for Edited: the paragraph itself stays when there are no pieces, or goes away.
	Drop   bool     `json:"drop,omitempty"`
	Before []string `json:"before,omitempty"` // new paragraphs in front of it
	After  []string `json:"after,omitempty"`  // and behind it
}

// Limits protect the computer from a file made to hurt it.
type Limits struct {
	File     int64         `json:"file"`     // bytes of the file
	Entries  int           `json:"entries"`  // files inside a DOCX
	Expanded int64         `json:"expanded"` // bytes of all files inside a DOCX when unpacked
	Part     int64         `json:"part"`     // bytes of one XML file inside a DOCX
	Depth    int           `json:"depth"`    // elements inside each other
	Blocks   int           `json:"blocks"`
	Text     int64         `json:"text"` // bytes of all text
	HTML     int64         `json:"html"` // bytes of Markdown from a web page; the rest is cut off
	Time     time.Duration `json:"time"`
	ScanTime time.Duration `json:"scan_time"` // instead of Time when the pages of a PDF are read from pictures
	Memory   int64         `json:"memory"`    // bytes the worker may use
}

// DefaultLimits are far above any normal document.
var DefaultLimits = Limits{
	File: 50 << 20, Entries: 10_000, Expanded: 500 << 20, Part: 40 << 20, Depth: 200,
	Blocks: 100_000, Text: 10 << 20, HTML: 200 << 10, Time: time.Minute, ScanTime: 5 * time.Minute, Memory: 1 << 30,
}

// Error is a failure as a code. Value is the limit that was passed, if any.
type Error struct {
	Code  string `json:"code"`
	Value int64  `json:"value,omitempty"`
}

func (e *Error) Error() string { return "parsers: " + e.Code }

// Is lets errors.Is compare by code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

const (
	CodeFormat    = "file_format"
	CodeTooBig    = "file_too_big"
	CodeExpanded  = "file_expands_too_much"
	CodeEntries   = "file_too_many_parts"
	CodeDepth     = "file_too_deep"
	CodeBlocks    = "file_too_long"
	CodeDamaged   = "file_damaged"
	CodeLocked    = "file_locked_or_old" // a password, or the format before DOCX
	CodeDoctype   = "file_doctype"       // XML that defines its own entities, which no DOCX needs
	CodeScanned   = "file_scanned"       // a PDF of pictures
	CodeNoWords   = "picture_no_words"   // a picture without any text
	CodeEmpty     = "document_empty"
	CodeEncoding  = "text_encoding"
	CodeOldViet   = "text_encoding_old_vietnamese" // looks like TCVN3 or VNI
	CodeTime      = "parse_time"
	CodeMemory    = "parse_memory"
	CodeCrashed   = "parse_crashed"
	CodePicture   = "picture_unreadable"
	CodePixels    = "picture_too_large"
	CodeWriteBack = "write_back" // the text could not be put into the original
)
