import { Check, CircleAlert, LoaderCircle, Search } from 'lucide-react';
import type { Look } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashionStore } from './fashion-context';
import { isWaiting } from './fashion-store';
import { LivePicture } from './live-picture';
import { whyOf } from './making-page';
import { AIMark, ClosePicture, Frame, Picture } from './picture';

export function ReviewPage({ looks, look }: { looks: Look[]; look: Look }) {
  const store = useFashionStore();
  const { busy, run } = useAction();
  const again = isWaiting(look) || look.newer !== '';
  const real = <Shot title={t('fashion.real')}><ClosePicture label={t('fashion.real')}><Picture kind="outfit" id={look.id} alt={t('fashion.outfit_of', { name: look.name })} /></ClosePicture></Shot>;
  const made = (title: string) => (
    <Shot title={title}>
      <ClosePicture label={title} mark={<AIMark />}><Picture kind="picture" id={look.id} version={look.picture} alt={t('fashion.worn', { name: look.name })} /></ClosePicture>
    </Shot>
  );
  return (
    <>
      {look.code && look.state === 'done' && <Note tone="err" icon={CircleAlert} title={t('fashion.redo_failed')}>{whyOf(look.code)} {t('fashion.old_stays')}</Note>}
      <div className="grid grid-cols-[84px_minmax(0,1fr)] items-start gap-5" key={look.id}>
        <nav aria-label={t('fashion.outfits')} className="flex flex-col gap-2.5">
          {looks.map((one) => <Thumb key={one.id} look={one} on={one.id === look.id} onClick={() => store.show(one.id)} />)}
        </nav>
        <div className="flex min-w-0 flex-col gap-3">
          <p className="flex items-center gap-1.5 text-[13px] text-text-secondary"><Search className="size-3.5" aria-hidden />{t('fashion.closer_hint')}</p>
          {again ? (
            <div className="grid grid-cols-3 gap-4">
              {real}
              <div className="flex min-w-0 flex-col gap-2.5">
                {made(t('fashion.before'))}
                {look.newer && <Button disabled={busy} onClick={() => void run(() => store.choose(look.id, false))}>{t('fashion.keep_old')}</Button>}
              </div>
              <div className="flex min-w-0 flex-col gap-2.5">
                <Shot title={t('fashion.after')}>
                  {look.newer ? (
                    <ClosePicture label={t('fashion.after')} mark={<AIMark />}><Picture kind="newer" id={look.id} version={look.newer} alt={t('fashion.after')} /></ClosePicture>
                  ) : <LivePicture id={look.id} />}
                </Shot>
                {look.newer && <Button variant="primary" disabled={busy} onClick={() => void run(() => store.choose(look.id, true))}>{t('fashion.use_new')}</Button>}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-[minmax(0,1fr)_220px] items-start gap-5">
              <div className="grid grid-cols-2 gap-4">{real}{made(t('fashion.made_by_ai'))}</div>
              <Card title={t('fashion.compare')}>
                <ul className="flex flex-col gap-2 text-[13px]">
                  {(['fashion.look_pieces', 'fashion.look_colour', 'fashion.look_bag', 'fashion.look_shoes', 'fashion.look_body'] as const).map((key) => (
                    <li key={key} className="flex items-start gap-2"><span className="mt-[7px] size-1.5 shrink-0 rounded-full bg-accent" aria-hidden />{t(key)}</li>
                  ))}
                </ul>
                <p className="mt-3 text-caption text-text-muted">{t('fashion.compare_text')}</p>
              </Card>
            </div>
          )}
        </div>
      </div>
    </>
  );
}

function Shot({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <h3 className="mb-2 text-[13px] font-semibold text-text-secondary">{title}</h3>
      <Frame>{children}</Frame>
    </div>
  );
}

function Thumb({ look, on, onClick }: { look: Look; on: boolean; onClick: () => void }) {
  const waiting = isWaiting(look);
  const state = waiting ? 'fashion.thumb_making' : look.approved ? 'fashion.thumb_approved' : 'fashion.thumb_waits';
  return (
    <button type="button" disabled={!look.picture} aria-current={on ? 'true' : undefined} aria-label={`${look.name}, ${t(state)}`} data-tip={look.name} onClick={onClick} className={cn('cursor-pointer rounded-xl disabled:cursor-default', FOCUS)}>
      <Frame className={on ? 'border-accent ring-1 ring-accent' : ''}>
        {look.picture ? <Picture kind="picture" id={look.id} version={look.picture} alt="" /> : waiting ? <LivePicture id={look.id} small /> : <Picture kind="outfit" id={look.id} alt="" className="opacity-40" />}
        {(waiting || look.approved) && (
          <span className={cn('absolute bottom-1.5 right-1.5 grid size-6 place-items-center rounded-full', waiting ? 'bg-surface-popover text-info' : 'bg-success text-white')}>
            {waiting ? <LoaderCircle className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : <Check className="size-3.5" aria-hidden />}
          </span>
        )}
      </Frame>
    </button>
  );
}
