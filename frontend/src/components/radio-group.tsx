import type { KeyboardEvent, ReactNode, RefObject } from 'react';
import { cn, FOCUS } from '../lib/class-names';

type Option<T extends string> = { value: T; /** Its name, when the content does not say it. */ label?: string; content: ReactNode };

type Props<T extends string> = {
  label: string;
  options: readonly Option<T>[];
  value: T;
  onChange: (value: T) => void;
  /** How many stand in a row, so that up and down stay in their column. */
  columns?: number;
  className?: string;
  optionClass: string;
  /** Gets the option that Tab leads to. */
  first?: RefObject<HTMLButtonElement | null>;
};

/** One choice out of drawn options of any look. One Tab stop, arrows move the choice. */
export function RadioGroup<T extends string>({ label, options, value, onChange, columns = 1, className, optionClass, first }: Props<T>) {
  const now = options.findIndex((option) => option.value === value);
  const stop = Math.max(0, now); // the choice may be among options that are not shown
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: columns, ArrowUp: -columns }[event.key];
    if (!step) return;
    event.preventDefault();
    const to = stop + step;
    const next = Math.abs(step) === 1 ? (to + options.length) % options.length : to;
    const option = options[next];
    if (!option) return;
    onChange(option.value);
    event.currentTarget.querySelectorAll<HTMLElement>('[role=radio]')[next]?.focus();
  };
  return (
    <div role="radiogroup" aria-label={label} onKeyDown={onKeyDown} className={className}>
      {options.map((option, i) => (
        <button
          key={option.value}
          ref={i === stop ? first : undefined}
          type="button"
          role="radio"
          aria-checked={i === now}
          aria-label={option.label}
          tabIndex={i === stop ? 0 : -1}
          onClick={() => onChange(option.value)}
          className={cn('group cursor-pointer', optionClass, FOCUS)}
        >
          {option.content}
        </button>
      ))}
    </div>
  );
}
