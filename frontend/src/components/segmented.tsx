import type { KeyboardEvent, ReactNode } from 'react';
import { cn, FOCUS } from '../lib/class-names';

type Props<T extends string> = { label: string; /** full: the name when the label is short. */ options: readonly { value: T; label: string; icon?: ReactNode; full?: string }[]; small?: boolean; /** Undefined when none of them holds. */
  value: T | undefined; onChange: (value: T) => void };

const STEP: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };

/** One choice out of a few, side by side. Behaves as a radio group: one Tab stop, arrows move the choice. */
export function Segmented<T extends string>({ label, options, small, value, onChange }: Props<T>) {
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = STEP[event.key];
    if (!step) return;
    event.preventDefault();
    const next = (options.findIndex((option) => option.value === value) + step + options.length) % options.length;
    const option = options[next];
    if (!option) return;
    onChange(option.value);
    event.currentTarget.querySelectorAll<HTMLElement>('[role=radio]')[next]?.focus();
  };
  return (
    <div role="radiogroup" aria-label={label} onKeyDown={onKeyDown} className={cn('inline-flex w-fit max-w-full shrink-0 border border-border bg-surface-primary/60', small ? 'gap-0.5 rounded-[10px] p-0.5' : 'gap-1 rounded-xl p-1')}>
      {options.map((option, i) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-label={option.full}
          aria-checked={option.value === value}
          tabIndex={option.value === value || (i === 0 && !options.some((one) => one.value === value)) ? 0 : -1}
          onClick={() => option.value !== value && onChange(option.value)}
          className={cn('inline-flex cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-lg font-medium', small ? 'h-6 px-2 text-xs' : 'h-8 px-3 text-[13px]', `text-text-secondary transition-colors duration-150 hover:text-text-primary aria-checked:bg-accent-fill aria-checked:text-on-accent aria-checked:shadow-sm ${FOCUS}`)}
        >
          {option.icon}
          {option.label}
        </button>
      ))}
    </div>
  );
}
