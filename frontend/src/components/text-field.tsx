import { useId, type ReactNode, type Ref } from 'react';
import { cn, FOCUS } from '../lib/class-names';
import { countLetters, formatCount, lettersOver } from '../lib/count-letters';
import { t } from '../lib/translate';

type Props = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  field?: Ref<HTMLInputElement>;
  placeholder?: string;
  /** The most letters it may have. A longer text stays, and says how much has to go. */
  most?: number;
  /** Shows how many letters there are. */
  counted?: boolean;
  /** A key or a password: nobody beside the person can read it, and nothing keeps it. */
  secret?: boolean;
  /** Any other reason why the text cannot stay like this. */
  error?: string;
  /** A small button at the end of the line. */
  children?: ReactNode;
};

/** One line of text with its name above it. */
export function TextField({ label, value, onChange, disabled, field, placeholder, most = Infinity, counted = false, secret = false, error, children }: Props) {
  const id = useId();
  const over = lettersOver(value, most);
  const wrong = over ? t('field.too_long', { n: formatCount(over) }) : error;
  return (
    <div className="min-w-0 flex-1">
      <div className="mb-1.5 flex items-baseline justify-between gap-3">
        <label htmlFor={id} className="text-[13px] font-medium text-text-secondary">{label}</label>
        {counted && <LetterCount text={value} most={most} />}
      </div>
      <div className="relative">
        <input
          id={id}
          ref={field}
          type={secret ? 'password' : 'text'}
          autoComplete="off"
          spellCheck={secret ? false : undefined}
          value={value}
          disabled={disabled}
          placeholder={placeholder}
          aria-invalid={wrong ? true : undefined}
          aria-describedby={wrong ? `${id}-wrong` : undefined}
          onChange={(event) => onChange(event.target.value)}
          className={cn('h-9 w-full rounded-[var(--radius-control)] border bg-surface-primary px-3 text-body placeholder:text-text-muted disabled:opacity-45', wrong ? 'border-error' : 'border-border', !!children && 'pr-9', FOCUS)}
        />
        {children && <span className="absolute inset-y-0 right-0.5 grid place-items-center">{children}</span>}
      </div>
      {wrong && <p id={`${id}-wrong`} role="alert" className="mt-1 text-caption text-error">{wrong}</p>}
    </div>
  );
}

export function LetterCount({ text, most }: { text: string; most: number }) {
  return (
    <span className={cn('shrink-0 text-caption tabular-nums', lettersOver(text, most) ? 'font-semibold text-error' : 'text-text-muted')}>
      {formatCount(countLetters(text))} / {formatCount(most)}
    </span>
  );
}
