import { X } from 'lucide-react';
import { useEffect, useEffectEvent, useId, useRef, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { cn } from '../lib/class-names';
import { t } from '../lib/translate';
import { IconButton } from './icon-button';

type Props = {
  title: string;
  text?: string;
  /** It asks before something that cannot be undone. */
  alert?: boolean;
  wide?: boolean;
  /** Gets the focus when the dialog opens. */
  first: RefObject<HTMLElement | null>;
  onClose: () => void;
  footer: ReactNode;
  children?: ReactNode;
};

const STOPS = 'button:not(:disabled, [tabindex="-1"]), input:not(:disabled), textarea:not(:disabled), [contenteditable=true]';

/** The frame of every dialog. The page behind is switched off while it is open, then focus returns to where it was. */
export function Dialog({ title, text, alert = false, wide = false, first, onClose, footer, children }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const id = useId();

  useEffect(() => {
    const before = document.activeElement;
    const page = document.getElementById('win');
    if (page) page.inert = true;
    first.current?.focus();
    return () => {
      if (page) page.inert = false;
      if (before instanceof HTMLElement) before.focus();
    };
  }, [first]);

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.defaultPrevented) return; // a menu inside the dialog has used the key
    if (event.key === 'Escape') {
      event.preventDefault();
      onClose();
    }
    if (event.key !== 'Tab') return;
    const all = [...(box.current?.querySelectorAll<HTMLElement>(STOPS) ?? [])];
    const now = all.findIndex((element) => element === document.activeElement);
    const leaving = event.shiftKey ? now <= 0 : now === -1 || now === all.length - 1;
    if (!leaving) return;
    event.preventDefault();
    all.at(event.shiftKey ? -1 : 0)?.focus();
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => onKey(event);
    document.addEventListener('keydown', listen);
    return () => document.removeEventListener('keydown', listen);
  }, []);

  return createPortal(
    <div
      className="fixed inset-0 z-50 grid animate-overlay-in grid-rows-[minmax(0,1fr)] place-items-center bg-overlay p-6 backdrop-blur-sm"
      onPointerDown={(event) => event.target === event.currentTarget && onClose()}
    >
      <div
        ref={box}
        role={alert ? 'alertdialog' : 'dialog'}
        aria-modal="true"
        aria-labelledby={`${id}-title`}
        aria-describedby={text ? `${id}-text` : undefined}
        className={cn('flex max-h-full w-full animate-dialog-in flex-col rounded-[var(--radius-panel)] border border-border bg-surface-popover shadow-[var(--shadow-3)]', wide ? 'max-w-[640px]' : 'max-w-[480px]')}
      >
        <div className="flex items-start gap-3 px-5 pb-1 pt-4">
          <h2 id={`${id}-title`} className="min-w-0 flex-1 pt-1 text-[16.5px] font-semibold leading-snug">
            {title}
          </h2>
          <IconButton icon={X} label={t('common.close')} size="sm" onClick={onClose} />
        </div>
        <div className="flex min-h-0 flex-col gap-3 overflow-y-auto px-5 py-2 text-text-secondary">
          {text && <p id={`${id}-text`}>{text}</p>}
          {children}
        </div>
        <div className="flex flex-wrap justify-end gap-2 px-5 pb-4 pt-3">{footer}</div>
      </div>
    </div>,
    document.body,
  );
}
