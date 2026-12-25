import type { KeyboardEvent, ReactNode } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { ColumnPick } from './column-pick';
import type { Choice, ColumnSample, Question } from './report-api';
import { inSentence } from './report-text';

type Props = { question: Question; columns: ColumnSample[]; value: string; busy: boolean; onChange: (column: string) => void; children?: ReactNode; /** Inside another card: a line above instead of a frame. */ flat?: boolean };

/** Two columns that could both be meant. The values beside each other show the difference better than any words. */
export function ColumnQuestion({ question: { name, choices }, columns, value, busy, onChange, children, flat }: Props) {
  const title = t('report.which', { name: inSentence(name) });
  const other = choices.some(({ column }) => column === value) ? '' : value;
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const at = (Math.max(0, choices.findIndex(({ column }) => column === value)) + step + choices.length) % choices.length;
    const next = choices[at];
    if (next) onChange(next.column);
    event.currentTarget.querySelectorAll<HTMLElement>('[role=radio]')[at]?.focus();
  };
  return (
    <section aria-label={title} className={cn('flex flex-col gap-3.5', flat ? 'mt-2 border-t border-border pt-4' : 'rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary')}>
      <div>
        <h2 className="text-[16px] font-semibold">{title}</h2>
        <p className="text-[13px] text-text-secondary">{t('report.which_text', { n: String(choices.length) })}</p>
      </div>
      <div role="radiogroup" aria-label={title} onKeyDown={onKeyDown} className="grid grid-cols-2 gap-3">
        {choices.map((choice, i) => <ChoiceCard key={choice.column} choice={choice} checked={choice.column === value} stop={choice.column === value || (!!other && i === 0)} disabled={busy} onSelect={() => onChange(choice.column)} />)}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <div className="min-w-0">{children}</div>
        <span className="flex min-w-0 items-center gap-2 text-[13px] text-text-secondary">{t('report.other_column')}<ColumnPick needed label={t('report.other_column')} columns={columns.filter((column) => !choices.some((one) => one.column === column.name))} value={other} disabled={busy} onChange={onChange} /></span>
      </div>
    </section>
  );
}

type CardProps = { choice: Choice; checked: boolean; /** Tab stops here. */ stop: boolean; disabled: boolean; onSelect: () => void };

const ChoiceCard = ({ choice: { column, hint, samples }, checked, stop, disabled, onSelect }: CardProps) => (
  <button type="button" role="radio" aria-checked={checked} tabIndex={stop ? 0 : -1} disabled={disabled} onClick={onSelect} className={cn('group flex min-w-0 cursor-pointer flex-col gap-3 rounded-xl border border-border bg-surface-primary p-4 text-left transition-colors hover:border-text-muted aria-checked:border-accent aria-checked:bg-accent/10', FOCUS)}>
    <span className="flex w-full items-start gap-2.5">
      <span className="mt-0.5 grid size-[18px] shrink-0 place-items-center rounded-full border-[1.5px] border-text-muted text-transparent group-aria-checked:border-accent-fill group-aria-checked:bg-accent-fill group-aria-checked:text-on-accent"><span className="size-2 rounded-full bg-current" /></span>
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><b className="block text-[14.5px] font-semibold">{column}</b>{hint && <span className="block text-[13px] text-text-secondary">{hint}</span>}</span>
    </span>
    <span className="mt-auto flex w-full flex-col gap-1 rounded-lg bg-surface-tertiary/60 px-3 py-2 text-[13px] tabular-nums">
      {samples.map(({ label, value }, i) => <span key={i} className="flex justify-between gap-3"><span className="min-w-0 truncate text-text-secondary" title={label}>{label}</span><span className="shrink-0 font-medium">{value}</span></span>)}
    </span>
  </button>
);
