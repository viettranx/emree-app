import { CalendarDays } from 'lucide-react';
import { Button } from '../../components/button';
import { t } from '../../lib/translate';
import type { Empty } from './report-api';
import { inSentence, tellDay } from './report-text';

/** The file has nothing for these days or values. The nearest days that have something are one press away. */
export function NoRows({ empty: { from, to, first, last, nearest }, onSee }: { empty: Empty; onSee: (from: string, to: string) => void }) {
  return (
    <div className="grid min-h-0 flex-1 place-items-center overflow-y-auto p-6">
      <div className="max-w-[470px] text-center">
        <div className="mx-auto mb-4 grid size-14 place-items-center rounded-2xl bg-surface-tertiary text-text-muted"><CalendarDays className="size-6" aria-hidden /></div>
        <h2 className="text-[17px] font-semibold">{t('report.no_rows')}</h2>
        <p className="mt-1.5 leading-[1.6] text-text-secondary">
          {from && to && <span className="block">{t('report.no_rows_days', { from: tellDay(from), to: tellDay(to) })}</span>}
          {first && last && <span className="block">{t('report.file_days', { from: tellDay(first), to: tellDay(last) })}</span>}
        </p>
        <div className="mt-5 flex flex-wrap justify-center gap-2">
          {nearest.map(({ name, from: start, to: end }, i) => <Button key={name} variant={i ? 'secondary' : 'primary'} onClick={() => onSee(start, end)}>{t('report.see_days', { name: inSentence(name) })}</Button>)}
        </div>
      </div>
    </div>
  );
}
