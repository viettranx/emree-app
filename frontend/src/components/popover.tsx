import { useEffect, useRef, type KeyboardEvent, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { usePopup } from './use-popup';

type Props = { label: string; trigger: RefObject<HTMLButtonElement | null>; onClose: (returnFocus: boolean) => void; children: ReactNode };

/** A small box under a button, for more than a list of actions. Tab goes through it; Escape closes it. */
export function Popover({ label, trigger, onClose, children }: Props) {
  const box = useRef<HTMLDivElement>(null);
  usePopup(box, trigger, onClose);
  useEffect(() => (box.current?.querySelector<HTMLElement>('button, input') ?? box.current)?.focus({ preventScroll: true }), []);
  const onKeyDown = (event: KeyboardEvent) => {
    const stops = [...(box.current?.querySelectorAll<HTMLElement>('button:not(:disabled), input') ?? [])];
    const end = event.shiftKey ? stops[0] : stops.at(-1);
    // It hangs at the end of the document, so Tab would lead out of the window.
    if (event.key !== 'Escape' && !(event.key === 'Tab' && (!end || document.activeElement === end))) return;
    event.preventDefault();
    onClose(true);
  };
  return createPortal(
    <div ref={box} role="dialog" aria-label={label} tabIndex={-1} onKeyDown={onKeyDown} className="fixed left-0 top-0 z-[60] max-h-[calc(100vh-16px)] w-max max-w-[380px] animate-overlay-in overflow-y-auto rounded-xl border border-border bg-surface-popover p-1.5 shadow-[var(--shadow-2)] outline-none">
      {children}
    </div>,
    document.body,
  );
}
