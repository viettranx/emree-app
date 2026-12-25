import { Plus, X } from 'lucide-react';
import type { ReactNode } from 'react';
import { Button } from '../../../components/button';
import { IconButton } from '../../../components/icon-button';
import { t } from '../../../lib/translate';

type Props<T> = { label: string; items: T[]; most?: number; add: string; make: () => T; onChange: (items: T[]) => void; children: (item: T, set: (next: T) => void, index: number) => ReactNode };

/** A list of small things with a button to add one and one to take each away. */
export function ListEditor<T>({ label, items, most = 200, add, make, onChange, children }: Props<T>) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-2">
      {items.map((item, i) => (
        <div key={i} className="flex items-start gap-1">
          <div className="min-w-0 flex-1">{children(item, (next) => onChange(items.map((other, x) => (x === i ? next : other))), i)}</div>
          <IconButton size="sm" icon={X} label={t('flow.row_remove', { n: String(i + 1) })} className="mt-0.5" onClick={() => onChange(items.filter((_, x) => x !== i))} />
        </div>
      ))}
      {items.length < most && <Button size="sm" variant="ghost" icon={Plus} className="self-start" onClick={() => onChange([...items, make()])}>{add}</Button>}
    </div>
  );
}
