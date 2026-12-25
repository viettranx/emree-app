import { useId, type ReactNode, type Ref } from 'react';
import { cn, FOCUS } from '../lib/class-names';
import { formatCount, lettersOver } from '../lib/count-letters';
import { t } from '../lib/translate';

type Props = { ref?: Ref<HTMLTextAreaElement>; label: string; /** Stands above the text already, so it is only read out. */ unseen?: boolean; hint?: ReactNode; value: string; onChange: (value: string) => void; rows?: number; most?: number; error?: string; placeholder?: string };

/** Several lines of text with their name above them. */
export function TextArea({ ref, label, unseen = false, hint, value, onChange, rows = 4, most = Infinity, error, placeholder }: Props) {
  const id = useId();
  const over = lettersOver(value, most);
  const wrong = over ? t('field.too_long', { n: formatCount(over) }) : error;
  return (
    <div className="min-w-0">
      <label htmlFor={id} className={unseen ? 'sr-only' : 'mb-1.5 block text-[13px] font-medium text-text-secondary'}>{label}</label>
      <textarea
        ref={ref}
        id={id}
        rows={rows}
        value={value}
        placeholder={placeholder}
        spellCheck={false}
        aria-invalid={wrong ? true : undefined}
        aria-describedby={wrong ? `${id}-wrong` : undefined}
        onChange={(event) => onChange(event.target.value)}
        className={cn('block w-full resize-y rounded-[var(--radius-control)] border bg-surface-primary px-3 py-2 text-body placeholder:text-text-muted', wrong ? 'border-error' : 'border-border', FOCUS)}
      />
      {wrong ? <p id={`${id}-wrong`} role="alert" className="mt-1 text-caption text-error">{wrong}</p> : hint && <p className="mt-1 text-caption text-text-muted">{hint}</p>}
    </div>
  );
}
