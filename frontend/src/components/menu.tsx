import { Ellipsis, type LucideIcon } from 'lucide-react';
import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { cn } from '../lib/class-names';
import { IconButton } from './icon-button';
import { usePopup } from './use-popup';

export type MenuItem = { label: string; /** A quiet line below. */ hint?: string; icon: LucideIcon; onSelect: () => void; separated?: boolean; /** Set when the list is a choice out of a few: the icon then marks the chosen one. */ checked?: boolean };

/** A "more" button with a short list of actions. */
export function Menu({ label, items, size }: { label: string; items: MenuItem[]; size?: 'sm' | 'md' }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  return (
    <>
      <IconButton size={size} ref={trigger} icon={Ellipsis} label={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} />
      {open && <MenuList label={label} items={items} trigger={trigger} onClose={close} />}
    </>
  );
}

type ListProps = { label: string; /** Stands above the items, only to be read. */ head?: ReactNode; items: MenuItem[]; trigger: React.RefObject<HTMLButtonElement | null>; onClose: (returnFocus: boolean) => void };

/** The list itself, for any button that opens one. */
export function MenuList({ label, head, items, trigger, onClose }: ListProps) {
  const box = useRef<HTMLDivElement>(null);
  const about = useId();
  const buttons = () => [...(box.current?.querySelectorAll('button') ?? [])];

  usePopup(box, trigger, onClose);
  useLayoutEffect(() => (box.current?.querySelector<HTMLElement>('[aria-checked=true]') ?? box.current?.querySelector('button'))?.focus(), []);

  const onKeyDown = (event: KeyboardEvent) => {
    const all = buttons();
    const now = all.findIndex((button) => button === document.activeElement);
    const next = { ArrowDown: now + 1, ArrowUp: now - 1 + all.length, Home: 0, End: all.length - 1 }[event.key];
    if (event.key === 'Escape' || event.key === 'Tab') onClose(true);
    else if (next !== undefined) all[next % all.length]?.focus();
    else return;
    event.preventDefault();
  };

  return createPortal(
    <div
      ref={box}
      role="menu"
      aria-label={label}
      aria-describedby={head ? about : undefined}
      onKeyDown={onKeyDown}
      className={cn('fixed left-0 top-0 z-[60] w-max max-w-[360px] animate-overlay-in overflow-y-auto rounded-xl border border-border bg-surface-popover p-1.5 shadow-[var(--shadow-2)]', items.length > 15 ? 'max-h-[min(360px,calc(100vh-16px))]' : 'max-h-[calc(100vh-16px)]')}
    >
      {head && <div id={about} role="none">{head}</div>}
      {items.map(({ label: text, hint, icon: Icon, onSelect, separated, checked }) => (
        <div key={text} role="none" className={cn(separated && 'mt-1 border-t border-border pt-1')}>
          <button
            type="button"
            role={checked === undefined ? 'menuitem' : 'menuitemradio'}
            aria-checked={checked}
            tabIndex={-1}
            // Focus goes back first, so a dialog opened here returns it to the button, not to a menu that is gone.
            onClick={() => {
              onClose(true);
              onSelect();
            }}
            className="flex w-full cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-left text-[13px] outline-none hover:bg-surface-tertiary focus:bg-surface-tertiary"
          >
            <Icon className={cn('size-3.5 shrink-0', checked !== undefined && 'text-accent', checked === false && 'invisible')} aria-hidden />
            {hint ? <span className="min-w-0 flex-1">{text}<span className="block text-caption text-text-muted">{hint}</span></span> : text}
          </button>
        </div>
      ))}
    </div>,
    document.body,
  );
}
