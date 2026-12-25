import { useRef, useState, type FormEvent } from 'react';
import { Button } from '../../components/button';
import { DateField } from '../../components/date-field';
import { Dialog } from '../../components/dialog';
import { t } from '../../lib/translate';
import { tellDay } from './report-text';
import { useSession } from './reports-context';

type Props = { from: string; to: string; /** The first and last day of the file, where the page knows better than what was read at first. */ first?: string; last?: string; onClose: () => void; onDone: (from: string, to: string) => void };

/** Asks for two days. */
export function DatesDialog({ from, to, first, last, onClose, onDone }: Props) {
  const opened = useSession((state) => state.opened);
  const start = first ?? opened?.from ?? '';
  const end = last ?? opened?.to ?? '';
  const [days, setDays] = useState({ from: from || start, to: to || end });
  const see = useRef<HTMLButtonElement>(null);
  const turned = !!days.from && !!days.to && days.from > days.to;
  const fits = !!days.from && !!days.to && !turned;
  const send = (event: FormEvent) => {
    event.preventDefault();
    if (!fits) return;
    onClose();
    onDone(days.from, days.to);
  };
  return (
    <Dialog title={t('report.days_title')} first={see} onClose={onClose} footer={<><Button onClick={onClose}>{t('common.cancel')}</Button><Button ref={see} type="submit" form="report-days" variant="primary" disabled={!fits}>{t('report.see')}</Button></>}>
      <form id="report-days" onSubmit={send} className="flex flex-col gap-3 text-text-primary">
        <div className="grid grid-cols-2 gap-3">
          <DateField label={t('report.from_day')} value={days.from} onChange={(next) => setDays((now) => ({ ...now, from: next }))} />
          <DateField label={t('report.to_day')} value={days.to} onChange={(next) => setDays((now) => ({ ...now, to: next }))} />
        </div>
        {turned && <p role="alert" className="text-caption text-error">{t('report.days_turned')}</p>}
        {start && end && <p className="text-[13px] text-text-secondary">{t('report.file_days', { from: tellDay(start), to: tellDay(end) })}</p>}
      </form>
    </Dialog>
  );
}
