import { useState, type RefObject } from 'react';
import { Button } from '../../components/button';
import { Checkbox } from '../../components/checkbox';
import { Popover } from '../../components/popover';
import { FOCUS, cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { inSentence } from './report-text';

type Props = { name: string; values: string[]; chosen: string[]; trigger: RefObject<HTMLButtonElement | null>; onClose: (returnFocus: boolean) => void; onChange: (values: string[]) => void };

/** From this many values on, looking for one is faster than reading them all. */
const MANY = 12;
const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').replace(/đ/gi, 'd').toLowerCase();

/** The values of one column, several at once. Nothing changes before "Xem". */
export function DimensionList({ name, values, chosen, trigger, onClose, onChange }: Props) {
  const [ticked, setTicked] = useState(chosen);
  const [looked, setLooked] = useState('');
  const done = (next: string[]) => {
    onClose(true);
    const all = next.length === values.length ? [] : next;
    if (all.join('\n') !== chosen.join('\n')) onChange(all);
  };
  const found = values.filter((value) => plain(value).includes(plain(looked.trim())));
  return (
    <Popover label={name} trigger={trigger} onClose={onClose}>
      {values.length > MANY && <input value={looked} onChange={(event) => setLooked(event.target.value)} aria-label={t('report.look_for', { name: inSentence(name) })} placeholder={t('report.look_for', { name: inSentence(name) })} className={cn('mb-1 h-9 w-full rounded-[var(--radius-control)] border border-border bg-surface-primary px-3 text-[13px] placeholder:text-text-muted', FOCUS)} />}
      <div className="max-h-[330px] min-w-[220px] overflow-y-auto px-1.5 [overflow-wrap:anywhere]">
        {found.map((value) => <Checkbox key={value} label={value} checked={ticked.includes(value)} onChange={(on) => setTicked(on ? values.filter((one) => one === value || ticked.includes(one)) : ticked.filter((one) => one !== value))} />)}
        {found.length === 0 && <p className="py-2 text-[13px] text-text-muted">{t('report.look_none')}</p>}
      </div>
      <div className="mt-1 flex justify-between gap-2 border-t border-border px-1 pt-1.5">
        <Button size="sm" variant="ghost" onClick={() => done([])}>{t('report.all')}</Button>
        <Button size="sm" variant="primary" onClick={() => done(ticked)}>{t('report.see')}</Button>
      </div>
    </Popover>
  );
}
