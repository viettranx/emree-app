import { t } from '../../lib/translate';
import type { Draft, Pill } from './draft';
import { kindOf, splitName } from './file-pill';

const BLOCK = /^(DIV|P)$/;

/** Reads the message box as text and pills. The browser's own line markup becomes line ends; nothing is read as HTML. */
export function readDraft(box: HTMLElement): Draft {
  const draft: Draft = [];
  let started = false;
  const add = (text: string) => {
    const last = draft.length - 1;
    if (typeof draft[last] === 'string') draft[last] += text;
    else draft.push(text);
  };
  const visit = (node: Node) => {
    if (node instanceof Text) {
      if (node.data) add(node.data.replaceAll('\u00a0', ' '));
    } else if (node instanceof HTMLElement) {
      const block = BLOCK.test(node.tagName);
      if (block && started) add('\n');
      if (node.dataset.token !== undefined) draft.push(pillOf(node));
      else if (node.tagName === 'BR') {
        // The last one only holds the line open.
        if (node.nextSibling) add('\n');
      } else node.childNodes.forEach(visit);
    }
    started = true;
  };
  box.childNodes.forEach(visit);
  return draft;
}

function pillOf({ dataset }: HTMLElement): Pill {
  const { token = '', name = '', path = '', size, order, gone } = dataset;
  return { token, name, path, size: Number(size), order: Number(order), gone: gone !== undefined };
}

/** A copy of the drawn pill for a file. Names are untrusted, so they are only ever set as text. */
export function pillNode(mould: HTMLElement, { token, name, path, size, order, gone }: Pill): HTMLElement {
  const node = document.importNode(mould, true);
  const { stem, ending } = splitName(name);
  const set = (part: string, change: (element: HTMLElement) => void) => node.querySelectorAll<HTMLElement>(`[data-part=${part}]`).forEach(change);
  Object.assign(node.dataset, { token, name, path, size: String(size), order: String(order), kind: kindOf(ending) });
  if (gone) node.dataset.gone = '';
  set('stem', (element) => (element.textContent = stem));
  set('ending', (element) => (element.textContent = ending));
  set('menu', (element) => {
    element.dataset.tip = gone ? t('file.gone_tip', { path }) : path;
    element.setAttribute('aria-label', t(gone ? 'file.label_gone' : 'file.label', { name }));
  });
  set('drop', (element) => element.setAttribute('aria-label', t('file.drop', { name })));
  return node;
}

export function writeDraft(box: HTMLElement, mould: HTMLElement, draft: Draft) {
  const nodes: (string | Node)[] = draft.map((part) => (typeof part === 'string' ? part : pillNode(mould, part)));
  const last = draft.at(-1);
  if (typeof last === 'string' && last.endsWith('\n')) nodes.push(document.createElement('br'));
  box.replaceChildren(...nodes);
}

/** Where the caret was, or the end of the text. Never inside a pill. */
export function caretIn(box: HTMLElement, known: Range | null): Range {
  const range = document.createRange();
  const start = known?.startContainer;
  if (known && start && box.contains(start)) {
    const pill = (start instanceof Element ? start : start.parentElement)?.closest('[data-token]');
    if (!pill) return known;
    range.setStartAfter(pill);
  } else {
    range.selectNodeContents(box);
    range.collapse(false);
  }
  return range;
}

export function select({ startContainer, startOffset, endContainer, endOffset }: Range) {
  getSelection()?.setBaseAndExtent(startContainer, startOffset, endContainer, endOffset);
}

/** WebKit drops this mark when a pill is put in or comes back with redo. Without it the name of a file could be typed over. */
export function lockPills(box: HTMLElement) {
  box.querySelectorAll('[data-token]:not([contenteditable=false])').forEach((pill) => pill.setAttribute('contenteditable', 'false'));
}

/** Changes the selected part the way typing does, so that undo knows of it. By hand where the browser cannot. */
export function replaceSelected(box: HTMLElement, pill: HTMLElement | null) {
  // Only a shell goes through the editor, and is filled afterwards: WebKit takes richer content apart and spills the name into the text.
  const shell = pill?.cloneNode();
  if (shell instanceof HTMLElement) shell.textContent = '-';
  if (typeof document.execCommand !== 'function' || !(shell instanceof HTMLElement ? document.execCommand('insertHTML', false, `${shell.outerHTML}&nbsp;`) : document.execCommand('delete'))) {
    const range = getSelection()?.rangeCount ? getSelection()?.getRangeAt(0) : null;
    range?.deleteContents();
    if (shell) {
      range?.insertNode(document.createTextNode('\u00a0'));
      range?.insertNode(shell);
    }
    box.normalize();
  }
  const placed = pill && [...box.querySelectorAll<HTMLElement>('[data-token]')].find(({ dataset }) => dataset.token === pill.dataset.token);
  if (!placed) return;
  placed.replaceChildren(...pill.childNodes);
  lockPills(box);
  // Browsers do not agree on where the caret is now.
  const after = placed.nextSibling;
  if (after instanceof Text && after.data) getSelection()?.collapse(after, 1);
}
