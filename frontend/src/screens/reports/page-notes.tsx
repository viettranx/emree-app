import { Info, TriangleAlert } from 'lucide-react';
import { useCallback, useRef, useState } from 'react';
import { Popover } from '../../components/popover';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import type { PageNote } from './report-api';

/** What to know about the numbers. How many there are is always seen. */
export function PageNotes({ notes }: { notes: PageNote[] }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = useCallback((returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  }, []);
  const label = t('report.notes', { n: String(notes.length) });
  const warns = notes.some(({ tone }) => tone === 'warn');
  return (
    <>
      <button ref={trigger} type="button" aria-label={label} data-tip={label} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)} className={cn('inline-flex h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-[var(--radius-control)] px-2.5 text-[13px] font-semibold hover:bg-surface-tertiary', warns ? 'text-warning-text' : 'text-text-secondary', FOCUS)}>
        <Info className="size-4 shrink-0" aria-hidden />{notes.length}
      </button>
      {open && (
        <Popover label={t('report.notes_title')} trigger={trigger} onClose={close}>
          <div className="w-[340px] px-2.5 py-2">
            <h3 className="mb-2 text-[14px] font-semibold">{t('report.notes_title')}</h3>
            <ul className="flex flex-col gap-2.5 text-[13px] leading-[1.55]">
              {notes.map(({ text, tone }) => {
                const Icon = tone === 'warn' ? TriangleAlert : Info;
                return <li key={text} className="flex gap-2"><Icon className={cn('mt-[3px] size-3.5 shrink-0', tone === 'warn' ? 'text-warning' : 'text-text-muted')} aria-hidden /><span className="min-w-0 [overflow-wrap:anywhere]">{text}</span></li>;
              })}
            </ul>
          </div>
        </Popover>
      )}
    </>
  );
}
