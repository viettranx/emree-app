import type { Attachment } from '../../api/localai/internal/api';
import type { File } from '../../api/localai/internal/workflows/chat';

/** A chosen file that waits in the message box. order says which was chosen first; gone: Go has forgotten it. */
export type Pill = Attachment & { order: number; gone: boolean };
/** What is typed and not sent: text, with a file wherever one stands in the sentence. */
export type Draft = (string | Pill)[];

/** The limit of internal/workflows/chat/files.go. */
export const MAX_FILES = 10;

export const pillsOf = (draft: Draft): Pill[] => draft.filter((part) => typeof part !== 'string');
export const isBlank = (draft: Draft) => draft.every((part) => typeof part === 'string' && !part.trim());

/** The form Go takes: "[[file:1]]" stands where the first file of the list does. */
export function toMessage(draft: Draft): { text: string; tokens: string[] } {
  const tokens: string[] = [];
  const text = draft.map((part) => {
    // A mark that was typed must not be taken for a file.
    if (typeof part === 'string') return part.replace(/\[\[(?=file:\d+\]\])/g, '[ [');
    tokens.push(part.token);
    return `[[file:${tokens.length}]]`;
  });
  return { text: text.join('').trim(), tokens };
}

/** The way back, for a message that was sent. A mark without a file stays text, a file without a mark goes to the end. */
export function fromMessage(text: string, files: File[]): (string | File)[] {
  const used = new Set<File>();
  const parts = text.split(/(\[\[file:\d+\]\])/).map((part) => {
    const file = files[Number(/^\[\[file:(\d+)\]\]$/.exec(part)?.[1]) - 1];
    if (!file) return part;
    used.add(file);
    return file;
  });
  return [...parts, ...files.filter((file) => !used.has(file))].filter((part) => part !== '');
}

/** Go forgets the files that were chosen first, so when one is unknown it is the oldest. */
export function withOldestGone(draft: Draft): Draft {
  const known = pillsOf(draft).filter(({ gone }) => !gone);
  const oldest = Math.min(...known.map(({ order }) => order));
  return draft.map((part) => (typeof part !== 'string' && part.order === oldest ? { ...part, gone: true } : part));
}

/** Puts a file in the place of an older one, or at the end. */
export function withFile(draft: Draft, pill: Pill, instead?: string): Draft {
  if (draft.some((part) => typeof part !== 'string' && part.token === instead)) {
    return draft.map((part) => (typeof part !== 'string' && part.token === instead ? pill : part));
  }
  return [...draft, pill, ' '];
}
