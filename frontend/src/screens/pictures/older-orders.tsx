import { Trash2 } from 'lucide-react';
import { useState } from 'react';
import type { Drawing } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { IconButton } from '../../components/icon-button';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { Frame } from '../fashion/picture';
import { Drawn } from './drawn';
import { usePicturesStore } from './pictures-context';
import { isWaiting, type Work } from './pictures-store';

const AT_ONCE = 8;

/** What was made before, one picture for each order. */
export function OlderOrders({ work, orders }: { work: Work; orders: Drawing[][] }) {
  const store = usePicturesStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const [most, setMost] = useState(AT_ONCE);
  const done = orders.filter((all) => all.some(({ state }) => state === 'done') && !all.some(isWaiting));
  if (!done.length) return null;
  const remove = async (all: Drawing[]) => {
    const yes = await confirm({ title: t('picture.remove_title', { n: String(all.length) }), text: t('picture.remove_text'), confirmLabel: t('picture.remove'), danger: true });
    if (yes) await run(() => store.remove(all));
  };
  return (
    <Card title={t('picture.older')}>
      <ul className="grid grid-cols-[repeat(auto-fill,minmax(120px,1fr))] gap-3">
        {done.slice(0, most).map((all) => {
          const first = all.find(({ state }) => state === 'done')!;
          return (
            <li key={first.batch} className="relative min-w-0">
              <button type="button" onClick={() => store.show(work, all)} className={`block w-full cursor-pointer rounded-xl text-left ${FOCUS}`}>
                <Frame shape="aspect-square"><Drawn drawing={first} /></Frame>
                <span className="mt-1.5 block truncate text-[13px]" title={first.words}>{first.words}</span>
              </button>
              <span className="absolute right-1.5 top-1.5 rounded-lg bg-surface-popover/90"><IconButton icon={Trash2} size="sm" label={t('picture.remove_these', { words: first.words })} disabled={busy} onClick={() => void remove(all)} /></span>
            </li>
          );
        })}
      </ul>
      {done.length > most && <Button size="sm" className="mt-3" onClick={() => setMost(most + AT_ONCE)}>{t('picture.more')}</Button>}
    </Card>
  );
}
