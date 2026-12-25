import { Check, ChevronDown } from 'lucide-react';
import { useRef, useState } from 'react';
import { cn, FOCUS } from '../lib/class-names';
import { MenuList } from './menu';

type Props<T extends string> = { label: string; options: readonly { value: T; label: string }[]; value: T; onChange: (value: T) => void; disabled?: boolean; /** The name already stands beside it. */ bare?: boolean };

/** One choice out of a list, with its name above it. */
export function Select<T extends string>({ label, options, value, onChange, disabled, bare }: Props<T>) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const shown = options.find((option) => option.value === value)?.label ?? '';
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  return (
    <div className={bare ? 'w-72' : 'min-w-0 flex-1'}>
      {!bare && <span className="mb-1.5 block text-[13px] font-medium text-text-secondary" aria-hidden>{label}</span>}
      <button
        ref={trigger}
        type="button"
        disabled={disabled}
        aria-label={`${label}: ${shown}`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={cn('flex h-9 w-full cursor-pointer items-center gap-2 rounded-[var(--radius-control)] border border-border bg-surface-primary px-3 text-left text-body transition-colors hover:border-text-muted disabled:cursor-not-allowed disabled:opacity-45', FOCUS)}
      >
        <span className="min-w-0 flex-1 truncate">{shown}</span>
        <ChevronDown className="size-3.5 shrink-0 text-text-muted" aria-hidden />
      </button>
      {open && (
        <MenuList
          label={label}
          trigger={trigger}
          onClose={close}
          items={options.map((option) => ({ label: option.label, icon: Check, checked: option.value === value, onSelect: () => option.value !== value && onChange(option.value) }))}
        />
      )}
    </div>
  );
}
