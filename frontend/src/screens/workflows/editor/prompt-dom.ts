import { t } from '../../../lib/translate';
import { readSegments, type Segment } from '../setting-values';

const PILL = 'mx-0.5 inline-block max-w-full cursor-pointer truncate rounded-md bg-accent/12 px-1.5 align-bottom text-[13px] font-medium leading-5 text-accent-text';
const BLOCK = /^(DIV|P)$/;

/** The words on a piece that is filled in later. */
export function nameOfPiece({ var: variable, field, auto, label }: Segment): string {
  if (auto === 'date') return t('flow.auto_date');
  if (auto === 'month') return t('flow.auto_month');
  if (auto === 'index') return t('flow.auto_index');
  return label || field || variable || '…';
}

/** Joins texts that stand side by side, so that the same words always have the same form. */
export function tidyPieces(pieces: Segment[]): Segment[] {
  const out: Segment[] = [];
  for (const piece of pieces) {
    const last = out.at(-1);
    if (piece.text === undefined) out.push(piece);
    else if (piece.text === '') continue;
    else if (last?.text !== undefined) out[out.length - 1] = { text: last.text + piece.text };
    else out.push({ text: piece.text });
  }
  return out;
}

/** Reads the box. Only text and our own pieces count, whatever else the browser put in. */
export function readPrompt(box: HTMLElement): Segment[] {
  const pieces: Segment[] = [];
  const visit = (node: Node) => {
    if (node instanceof Text) pieces.push({ text: node.data.replaceAll('\u00a0', ' ') });
    else if (node instanceof HTMLElement) {
      if (node.dataset.piece !== undefined) return void pieces.push(...readSegments([JSON.parse(node.dataset.piece)]));
      if (node.tagName === 'BR') return void (node.nextSibling && pieces.push({ text: '\n' })); // the last one only holds the line open
      if (BLOCK.test(node.tagName) && pieces.length > 0) pieces.push({ text: '\n' });
      node.childNodes.forEach(visit);
    }
  };
  box.childNodes.forEach(visit);
  return tidyPieces(pieces);
}

/** A piece as a small button inside the sentence. Its words may come from a stranger's file, so they are only set as text. */
export function pillOf(piece: Segment): HTMLElement {
  const pill = document.createElement('button');
  pill.type = 'button';
  pill.contentEditable = 'false';
  pill.dataset.piece = JSON.stringify(piece);
  pill.className = PILL;
  pill.textContent = nameOfPiece(piece);
  pill.dataset.tip = t('flow.piece_tip');
  return pill;
}

export function writePrompt(box: HTMLElement, pieces: Segment[]) {
  const nodes: Node[] = pieces.map((piece) => (piece.text === undefined ? pillOf(piece) : document.createTextNode(piece.text)));
  if (pieces.at(-1)?.text?.endsWith('\n')) nodes.push(document.createElement('br'));
  box.replaceChildren(...nodes);
}

/** Puts something where the caret was, or at the end. */
export function insertAt(box: HTMLElement, known: Range | null, node: Node) {
  const range = known && box.contains(known.startContainer) ? known : document.createRange();
  if (range !== known) {
    range.selectNodeContents(box);
    range.collapse(false);
  }
  const pill = (range.startContainer instanceof Element ? range.startContainer : range.startContainer.parentElement)?.closest('[data-piece]');
  if (pill) range.setStartAfter(pill);
  range.deleteContents();
  range.insertNode(node);
  range.setStartAfter(node);
  range.collapse(true);
  box.focus();
  getSelection()?.setBaseAndExtent(range.startContainer, range.startOffset, range.startContainer, range.startOffset);
}
