import { ChevronDown, type LucideIcon } from 'lucide-react';
import { useCallback, useRef, useState, type ReactNode, type RefObject } from 'react';
import { cn, FOCUS } from '../lib/class-names';

type Props = {
  /** What is chosen here. Shown in front of the value unless it is quiet. */
  label: string;
  quiet?: boolean;
  value: string;
  icon?: LucideIcon;
  /** Something else than usual is chosen. */
  on?: boolean;
  wide?: boolean;
  disabled?: boolean;
  /** What opens under the button. */
  children: (trigger: RefObject<HTMLButtonElement | null>, close: (returnFocus: boolean) => void) => ReactNode;
};

/** A button that shows what is chosen and opens the choices, for a row of filters or a narrow line. */
export function PickButton({ label, quiet = false, value, icon: Icon, on = false, wide = false, disabled, children }: Props) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = useCallback((returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  }, []);
  return (
    <>
      <button
        ref={trigger}
        type="button"
        disabled={disabled}
        aria-label={`${label}: ${value}`}
        aria-haspopup="true"
        aria-expanded={open}
        title={value}
        onClick={() => setOpen(!open)}
        className={cn('inline-flex min-h-9 max-w-full cursor-pointer items-center gap-2 rounded-[var(--radius-control)] border px-3 text-left text-[13px] transition-colors disabled:cursor-not-allowed disabled:opacity-45', on ? 'border-accent bg-accent/10' : 'border-border bg-surface-primary hover:border-text-muted', wide && 'w-full', FOCUS)}
      >
        {Icon && <Icon className={cn('size-3.5 shrink-0', on ? 'text-accent' : 'text-text-muted')} aria-hidden />}
        <span className="min-w-0 flex-1 truncate">{!quiet && <span className="text-text-muted">{label}: </span>}<b className="font-medium">{value}</b></span>
        <ChevronDown className="size-3.5 shrink-0 text-text-muted" aria-hidden />
      </button>
      {open && children(trigger, close)}
    </>
  );
}
