import { Plus } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent, type MouseEvent } from 'react';
import { MenuList, type MenuItem } from '../../../components/menu';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { readSegments, type Segment } from '../setting-values';
import { PieceDialog } from './piece-dialog';
import { insertAt, pillOf, readPrompt, tidyPieces, writePrompt } from './prompt-dom';

/** A thing that can be put into the text. `then` runs after the text was changed, for the wire that brings it. */
export type Insert = Pick<MenuItem, 'label' | 'icon' | 'separated'> & { piece: Segment; then?: () => void };
type Props = { label: string; value: unknown; error?: boolean; inserts: Insert[]; readOnly: boolean; onChange: (pieces: Segment[]) => void };

const same = (a: Segment[], b: Segment[]) => JSON.stringify(a) === JSON.stringify(b);

/**
 * A text with places that are filled in while the workflow runs. The browser owns what is typed, because an input method
 * for Vietnamese loses letters when the text is changed under it; React only writes when the text changed elsewhere.
 */
export function PromptField({ label, value, error, inserts, readOnly, onChange }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const caret = useRef<Range | null>(null);
  const composing = useRef(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const [menu, setMenu] = useState(false);
  const [open, setOpen] = useState<HTMLElement | null>(null);
  const pieces = tidyPieces(readSegments(value));
  const wanted = JSON.stringify(pieces);

  useLayoutEffect(() => {
    if (!box.current || composing.current) return;
    const next = readSegments(JSON.parse(wanted));
    if (!same(readPrompt(box.current), next) || !box.current.hasChildNodes()) writePrompt(box.current, next);
  }, [wanted]);
  useEffect(() => {
    const remember = () => {
      const range = getSelection()?.rangeCount ? getSelection()?.getRangeAt(0) : null;
      if (range && box.current?.contains(range.startContainer)) caret.current = range.cloneRange();
    };
    document.addEventListener('selectionchange', remember);
    return () => document.removeEventListener('selectionchange', remember);
  }, []);

  const changed = () => box.current && onChange(readPrompt(box.current));
  const put = (node: Node) => {
    if (!box.current) return;
    insertAt(box.current, caret.current, node);
    changed();
  };
  const onPaste = (event: ClipboardEvent) => {
    event.preventDefault();
    const text = event.clipboardData.getData('text/plain').replace(/\r\n?/g, '\n');
    if (readOnly || !text) return;
    if (typeof document.execCommand === 'function' && document.execCommand('insertText', false, text)) return;
    put(document.createTextNode(text));
  };
  const onClick = (event: MouseEvent) => {
    const pill = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-piece]') : null;
    if (pill && !readOnly) setOpen(pill);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    // No bold by shortcut: only words and pieces are kept.
    if ((event.metaKey || event.ctrlKey) && ['b', 'i', 'u'].includes(event.key)) event.preventDefault();
  };
  const finish = (piece: Segment | null) => {
    if (piece) open?.replaceWith(pillOf(piece));
    else open?.remove();
    setOpen(null);
    changed();
  };

  return (
    <div className={cn('rounded-[var(--radius-control)] border bg-surface-primary focus-within:border-accent', error ? 'border-error' : 'border-border')}>
      <div
        ref={box}
        role="textbox"
        aria-multiline
        aria-label={label}
        aria-invalid={error || undefined}
        aria-readonly={readOnly}
        contentEditable={!readOnly}
        suppressContentEditableWarning
        data-blank={pieces.length === 0 || undefined}
        data-placeholder={t('flow.prompt_hint')}
        onInput={changed}
        onCompositionStart={() => (composing.current = true)}
        onCompositionEnd={() => { composing.current = false; changed(); }}
        onPaste={onPaste}
        onDrop={(event) => event.preventDefault()}
        onClick={onClick}
        onKeyDown={onKeyDown}
        className="relative max-h-72 min-h-20 overflow-y-auto whitespace-pre-wrap px-3 py-2 text-body leading-6 text-wrap outline-none [overflow-wrap:anywhere] data-blank:before:pointer-events-none data-blank:before:absolute data-blank:before:text-text-muted data-blank:before:content-[attr(data-placeholder)]"
      />
      {!readOnly && (
        <div className="border-t border-border p-1">
          <button ref={trigger} type="button" aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)} className={cn('inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-[12.5px] font-medium text-text-secondary hover:bg-surface-tertiary hover:text-text-primary', FOCUS)}><Plus className="size-3.5" aria-hidden />{t('flow.insert')}</button>
        </div>
      )}
      {menu && <MenuList label={t('flow.insert')} trigger={trigger} onClose={(back) => { setMenu(false); if (back) trigger.current?.focus(); }} items={inserts.map(({ piece, then, ...item }) => ({ ...item, onSelect: () => { put(pillOf(piece)); then?.(); } }))} />}
      {open && <PieceDialog piece={readSegments([JSON.parse(open.dataset.piece ?? '{}')])[0] ?? {}} onClose={() => setOpen(null)} onDone={finish} />}
    </div>
  );
}
