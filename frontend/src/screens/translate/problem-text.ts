import type { Issue } from '../../api/localai/internal/workflows/translate';
import { t, type TextKey } from '../../lib/translate';

/** Why a paragraph could not be translated: the checks in internal/workflows/translate/check.go. */
const CHECKS: Record<string, TextKey> = {
  marks: 'issue.marks',
  number: 'issue.number',
  term: 'issue.term',
  length: 'issue.length',
  language: 'issue.language',
  link: 'issue.link',
  too_long: 'issue.too_long',
  code: 'issue.fixed',
};

export function tellIssue({ codes }: Issue): string {
  const known = [...new Set(codes ?? [])].flatMap((code) => CHECKS[code] ?? []);
  return known.length ? known.map((key) => t(key)).join(' ') : t('issue.other');
}

/** Why a document failed, and whether starting it again can help. Codes of internal/parsers and of translate.Code. */
const DAMAGED = { text: 'document.why_damaged', again: false } as const;
const TOO_MUCH = { text: 'document.why_too_much', again: false } as const;
const ENCODING = { text: 'document.why_encoding', again: false } as const;
const REASONS: Record<string, { text: TextKey; again: boolean }> = {
  file_damaged: DAMAGED,
  file_doctype: DAMAGED,
  file_too_deep: DAMAGED,
  parse_crashed: DAMAGED,
  file_format: DAMAGED,
  file_too_big: TOO_MUCH,
  file_expands_too_much: TOO_MUCH,
  file_too_many_parts: TOO_MUCH,
  file_too_long: TOO_MUCH,
  parse_time: TOO_MUCH,
  parse_memory: TOO_MUCH,
  file_locked_or_old: { text: 'document.why_locked', again: false },
  text_encoding: ENCODING,
  text_encoding_old_vietnamese: ENCODING,
  language_same: { text: 'document.why_same', again: false },
  text_empty: { text: 'document.why_empty', again: false },
  write_back: { text: 'document.why_write', again: true },
  engine: { text: 'document.why_engine', again: true },
};

export function tellReason(code: string): { text: string; again: boolean } {
  const { text, again } = REASONS[code] ?? { text: 'document.why_other', again: true };
  return { text: t(text), again };
}

/** What the person should know about the file itself: the notes in internal/parsers/model.go. */
const NOTES: Record<string, TextKey> = {
  part_unread: 'note.part_unread',
  html_skipped: 'note.html_skipped',
  bookmarks_moved: 'note.bookmarks_moved',
  deletions_moved: 'note.deletions_moved',
};
const PARTS: Record<string, TextKey> = { comments: 'note.comments', diagrams: 'note.diagrams', charts: 'note.charts' };

function tellNote({ code, value = '' }: { code: string; value?: string }): string {
  const key = code === 'part_not_translated' ? PARTS[value] : NOTES[code];
  return t(key ?? 'note.other', { n: value }); // a kind this page does not know yet must not go unsaid
}

export const tellNotes = (notes: { code: string; value?: string }[]): string[] => [...new Set(notes.map(tellNote))];
