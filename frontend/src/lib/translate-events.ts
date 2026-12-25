// What Go tells about translations, in internal/workflows/translate/desk.go and run.go.

/** A part of a pasted text's translation. reset empties the paragraph first, because its last answer was refused. */
export type TextPiece = { id: string; paragraph: number; text: string; reset: boolean };
/** No more pieces follow; the checked translation can be loaded. */
export type TextDone = { id: string };
/** How far a document is. fraction counts the length of the text, done and total count paragraphs. */
export type DocumentProgress = { run: string; done: number; total: number; fraction: number; problems: number };
