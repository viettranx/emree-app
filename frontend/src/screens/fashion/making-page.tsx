import { CircleAlert, CircleCheck, Eye } from 'lucide-react';
import type { Look } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { t, type TextKey } from '../../lib/translate';
import { useFashion, useFashionStore } from './fashion-context';
import { isWaiting } from './fashion-store';
import { LivePicture, Stages } from './live-picture';
import { AIMark, Frame, Picture } from './picture';

const WHY: Record<string, TextKey> = { no_memory: 'fashion.why_memory', no_model: 'fashion.why_model', no_engine: 'fashion.why_engine', disk_full: 'fashion.why_disk' };
export const whyOf = (code: string) => t(WHY[code] ?? 'fashion.why_other');

/** Every outfit in its place, so that the pictures appear where the person waits for them. */
export function MakingPage({ looks }: { looks: Look[] }) {
  const store = useFashionStore();
  const now = useFashion((state) => state.now);
  const failed = looks.find(({ state }) => state === 'failed');
  const working = looks.some(isWaiting);
  const made = looks.filter(({ picture }) => picture).length;
  const phase = !now.id ? 'between' : now.stage === 'load' ? 'loading' : 'making';
  return (
    <>
      {failed && !working && <Note tone="err" icon={CircleAlert} title={t('fashion.failed', { name: failed.name })}>{whyOf(failed.code)} {made > 0 && t('fashion.kept')}</Note>}
      {(working || !failed) && (
        <Card>
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-2.5" role="status">
              {!working && <CircleCheck className="size-4 shrink-0 text-success" aria-hidden />}
              <b className="min-w-0 flex-1 font-semibold">{working ? t(`fashion.${phase}`, { n: String(made + 1), total: String(looks.length) }) : t('fashion.made', { n: String(made), total: String(looks.length) })}</b>
              {working && <span className="text-[13px] text-text-secondary">{t(`fashion.${phase}_hint`)}</span>}
            </div>
            {working && now.id && <Stages now={now} />}
          </div>
        </Card>
      )}
      <div className="mx-auto grid w-full max-w-[820px] grid-cols-3 gap-4">
        {looks.map((look) => (
          <div key={look.id} className="min-w-0">
            <Frame>
              {look.picture ? <><Picture kind="picture" id={look.id} version={look.picture} alt={t('fashion.worn', { name: look.name })} /><AIMark /></> : isWaiting(look) ? <LivePicture id={look.id} /> : <Picture kind="outfit" id={look.id} alt={t('fashion.outfit_of', { name: look.name })} className="opacity-40" />}
            </Frame>
            <p className="mt-1.5 truncate text-[13px] font-medium" title={look.name}>{look.name}</p>
            {look.picture && <Button size="sm" icon={Eye} className="mt-2 w-full" onClick={() => store.show(look.id)}>{t('fashion.review')}</Button>}
            {!look.picture && !isWaiting(look) && <p className="text-caption text-text-muted">{t('fashion.not_made')}</p>}
          </div>
        ))}
      </div>
    </>
  );
}
