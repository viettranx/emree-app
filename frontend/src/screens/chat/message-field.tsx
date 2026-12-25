import { useEffect, useEffectEvent, useImperativeHandle, useLayoutEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent, type MouseEvent, type Ref } from 'react';
import { File } from '../../api/localai/internal/workflows/chat';
import { t } from '../../lib/translate';
import type { Draft, Pill } from './draft';
import { caretIn, lockPills, pillNode, readDraft, replaceSelected, select, writeDraft } from './draft-dom';
import { FilePill, PillMenu, type OpenPill } from './file-pill';

export type FieldHandle = {
  focus: (options?: FocusOptions) => void;
  /** Puts other content in. Undo does not reach behind this. */
  write: (draft: Draft) => void;
  /** Puts a file at the caret, or in the place of the file with this token. */
  insert: (pill: Pill, instead?: string) => void;
  /** Writes words at the caret, with a space in front when one is missing. */
  say: (words: string) => void;
};

type Props = {
  ref: Ref<FieldHandle>;
  /** Only read when the field appears; after that the browser owns the content. */
  start: Draft;
  blank: boolean;
  placeholder: string;
  label?: string;
  /** While a message is on its way its text must not change. */
  locked: boolean;
  onChange: (draft: Draft) => void;
  onSend: () => void;
  onEscape?: () => void;
  /** Only where files can be put in. */
  onAgain?: (token: string) => void;
};

const EMPTY = new File();

/**
 * The message box: text with files as pills inside the sentence. React draws only the frame. Everything inside belongs to the
 * browser, because an input method for Vietnamese loses letters when the text is changed while a word is being composed.
 */
export function MessageField({ ref, start, blank, placeholder, label = t('chat.message'), locked, onChange, onSend, onEscape, onAgain }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const mould = useRef<HTMLSpanElement>(null);
  const caret = useRef<Range | null>(null);
  const composing = useRef(false);
  const later = useRef<(() => void)[]>([]);
  const [menu, setMenu] = useState<(OpenPill & { again?: string }) | null>(null);

  const changed = () => {
    if (!box.current) return;
    if (!composing.current) lockPills(box.current);
    onChange(readDraft(box.current));
  };

  /** Runs a change now, or right after the word that is being composed. */
  const whenSettled = (change: (box: HTMLElement, mould: HTMLElement) => void) => {
    const run = () => {
      const drawn = mould.current?.firstElementChild;
      if (!box.current || !(drawn instanceof HTMLElement)) return;
      change(box.current, drawn);
      changed();
    };
    if (composing.current) later.current.push(run);
    else run();
  };

  const focus = (options?: FocusOptions) => {
    if (!box.current) return;
    const range = caretIn(box.current, caret.current);
    box.current.focus(options);
    select(range);
  };

  const swap = (field: HTMLElement, old: Element, pill: HTMLElement | null) => {
    const range = document.createRange();
    range.selectNode(old);
    field.focus();
    select(range);
    replaceSelected(field, pill);
  };

  useImperativeHandle(ref, () => ({
    focus,
    write: (draft) => {
      whenSettled((field, drawn) => {
        writeDraft(field, drawn, draft);
        caret.current = null;
      });
    },
    say: (words) => {
      whenSettled((field) => {
        focus();
        const caretNow = getSelection()?.getRangeAt(0);
        const before = document.createRange();
        before.selectNodeContents(field);
        if (caretNow) before.setEnd(caretNow.startContainer, caretNow.startOffset);
        const text = /\S$/.test(before.toString()) ? ` ${words}` : words;
        put(field, text);
      });
    },
    insert: (pill, instead) => {
      whenSettled((field, drawn) => {
        const old = [...field.querySelectorAll<HTMLElement>('[data-token]')].find(({ dataset }) => dataset.token === instead);
        if (old) return swap(field, old, pillNode(drawn, pill));
        focus();
        replaceSelected(field, pillNode(drawn, pill));
      });
    },
  }));

  const first = useRef(start);
  useLayoutEffect(() => {
    const drawn = mould.current?.firstElementChild;
    if (box.current && drawn instanceof HTMLElement) writeDraft(box.current, drawn, first.current);
  }, []);

  // The dialog for a file takes the focus away, so the place of the caret is remembered.
  useEffect(() => {
    const remember = () => {
      const selection = getSelection();
      const range = selection?.rangeCount ? selection.getRangeAt(0) : null;
      if (range && box.current?.contains(range.startContainer)) caret.current = range.cloneRange();
    };
    document.addEventListener('selectionchange', remember);
    return () => document.removeEventListener('selectionchange', remember);
  }, []);

  // Only plain text can get in: no bold by shortcut, nothing dragged in. React's own event for this is another one.
  const allow = useEffectEvent((event: InputEvent) => {
    if (locked || event.inputType.startsWith('format') || event.inputType === 'insertFromDrop') event.preventDefault();
  });
  useEffect(() => {
    const field = box.current;
    const check = (event: InputEvent) => allow(event);
    field?.addEventListener('beforeinput', check);
    return () => field?.removeEventListener('beforeinput', check);
  }, []);

  const onCompositionEnd = () => {
    composing.current = false;
    // The browser still has to put the finished word in.
    setTimeout(() => {
      if (!composing.current) later.current.splice(0).forEach((run) => run());
    });
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.target !== event.currentTarget) return; // a button of a pill
    if (event.key === 'Escape' && onEscape && !composing.current) return onEscape();
    // While a Vietnamese letter is being composed, Enter belongs to the input method. Safari only tells by the code 229.
    if (event.key !== 'Enter' || event.shiftKey || composing.current || event.nativeEvent.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    onSend();
  };

  /** Through the editor, so that undo knows it. */
  const put = (field: HTMLElement, text: string) => {
    if (typeof document.execCommand === 'function' && document.execCommand('insertText', false, text)) return;
    const range = caretIn(field, caret.current);
    range.deleteContents();
    range.insertNode(document.createTextNode(text));
    range.collapse(false);
  };

  const onPaste = (event: ClipboardEvent) => {
    event.preventDefault();
    const text = event.clipboardData.getData('text/plain').replace(/\r\n?/g, '\n');
    if (!text || locked || composing.current) return;
    put(event.currentTarget instanceof HTMLElement ? event.currentTarget : document.body, text);
    changed();
  };

  const onClick = (event: MouseEvent) => {
    if (!(event.target instanceof Element)) return;
    const pill = event.target.closest<HTMLElement>('[data-token]');
    const button = event.target.closest<HTMLButtonElement>('button[data-part]');
    if (!pill || !button || locked) return;
    const { token, path = '', gone } = pill.dataset;
    if (button.dataset.part === 'drop') whenSettled((field) => swap(field, pill, null));
    else setMenu(menu ? null : { trigger: { current: button }, path, again: gone === undefined ? undefined : token });
  };

  return (
    <>
      <span ref={mould} hidden><FilePill file={EMPTY} inBox /></span>
      <div
        ref={box}
        role="textbox"
        aria-multiline
        aria-label={label}
        aria-readonly={locked}
        aria-placeholder={placeholder}
        data-placeholder={placeholder}
        data-blank={blank || undefined}
        contentEditable
        suppressContentEditableWarning
        onInput={changed}
        onCompositionStart={() => (composing.current = true)}
        onCompositionEnd={onCompositionEnd}
        onKeyDown={onKeyDown}
        onPaste={onPaste}
        onClick={onClick}
        className="relative block max-h-40 min-h-[38px] w-full overflow-y-auto text-wrap whitespace-pre-wrap px-3.5 pb-1.5 pt-3 leading-7 outline-none [overflow-wrap:anywhere] data-blank:before:pointer-events-none data-blank:before:absolute data-blank:before:text-text-muted data-blank:before:content-[attr(data-placeholder)]"
      />
      {menu && <PillMenu open={menu} onClose={() => setMenu(null)} onAgain={menu.again === undefined ? undefined : () => onAgain?.(menu.again ?? '')} />}
    </>
  );
}
