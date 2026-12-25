import { Check, ChevronRight, Clapperboard, Download, RefreshCw, Shirt, Square } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { FashionView } from '../../api/localai/internal/api';
import { LoadFailed } from '../../components/call-state';
import { Button } from '../../components/button';
import { useToast } from '../../components/toast';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashion, useFashionStore } from './fashion-context';
import { isNew, isWaiting } from './fashion-store';
import { FilmStep } from './film-step';
import { GetPage } from './get-page';
import { LockedPage } from './locked-page';
import { MakingPage } from './making-page';
import { Panel } from './panel';
import { PickPage } from './pick-page';
import { RamAdvice } from './ram-advice';
import { RedoDialog } from './redo-dialog';
import { ReviewPage } from './review-page';

/** Photos of outfits become pictures of a made-up model who wears them, and each waits for a yes. */
export function FashionScreen({ onBack }: { onBack: () => void }) {
  const store = useFashionStore();
  const view = useFashion((state) => state.view);
  const browsing = useFashion((state) => state.browsing);
  useEffect(() => {
    void store.load();
    return store.forget;
  }, [store]);
  if (view.status === 'ready' && (browsing || (view.data.pack.ready && view.data.pack.accepted)) && view.data.card && view.data.ram) return <Steps view={view.data} onBack={onBack} />;
  if (view.status === 'ready' && view.data.pack.id && view.data.card && view.data.ram) return <GetPage pack={view.data.pack} kept={(view.data.looks ?? []).some(({ picture }) => picture)} onBack={onBack} />;
  return (
    <Panel onBack={onBack}>
      {view.status === 'failed' && <LoadFailed message={view.message} onRetry={() => void store.load()} />}
      {view.status === 'ready' && <LockedPage view={view.data} />}
    </Panel>
  );
}

function Steps({ view, onBack }: { view: FashionView; onBack: () => void }) {
  const store = useFashionStore();
  const page = useFashion((state) => state.page);
  const shown = useFashion((state) => state.shown);
  const toast = useToast();
  const { busy, run } = useAction();
  const [redoing, setRedoing] = useState(false);
  const looks = view.looks ?? [];
  const made = looks.filter(({ picture }) => picture);
  const look = made.find(({ id }) => id === shown) ?? made[0];
  const reviewing = page === 'review' && !!look;
  const clips = view.clips ?? [];
  const working = looks.some(isWaiting);
  const missing = looks.filter(isNew).length;
  const approved = made.filter((one) => one.approved).length;
  const filming = (page === 'film' || page === 'filming' || page === 'watch') && (approved > 0 || clips.length > 0);
  const toFilm = () => store.go(clips.some(isWaiting) ? 'filming' : clips.length ? 'watch' : 'film');
  const next = made.find((one) => !one.approved && !isWaiting(one) && one.id !== look?.id);
  const toReview = () => store.show((made.find((one) => !one.approved) ?? made[0])?.id ?? '');
  const make = () => void run(store.make);
  const stop = <Button icon={Square} disabled={busy} onClick={() => void run(store.stop)}>{t('fashion.stop')}</Button>;
  const save = () =>
    void run(async () => {
      const n = await store.save({ pictures: true, clips: false, joined: false });
      if (n) toast(t('fashion.saved', { n: String(n) }));
    });

  const header = (
    <ol className="flex items-center gap-1.5" aria-label={t('fashion.steps')}>
      <StepTab n={1} label={t('fashion.step_pick')} on={!reviewing && !filming} onClick={() => store.go(working && missing ? 'making' : 'pick')} />
      <ChevronRight className="size-3.5 text-text-muted" aria-hidden />
      <StepTab n={2} label={t('fashion.step_review')} on={reviewing} disabled={!made.length} onClick={toReview} />
      <ChevronRight className="size-3.5 text-text-muted" aria-hidden />
      <StepTab n={3} label={t('fashion.step_film')} on={filming} disabled={!approved && !clips.length} onClick={toFilm} />
    </ol>
  );

  if (filming) return <FilmStep key={page} view={view} page={page} header={header} onBack={onBack} />;
  if (reviewing) {
    const again = isWaiting(look) || look.newer !== '';
    return (
      <Panel
        onBack={onBack}
        steps={header}
        say={look.newer ? t('fashion.say_choose') : t('fashion.say_approved', { n: String(approved), total: String(looks.length) })}
        buttons={
          <>
            {working && stop}
            {!isWaiting(look) && <Button icon={RefreshCw} disabled={busy} onClick={() => setRedoing(true)}>{t(look.newer ? 'fashion.redo_more' : 'fashion.redo')}</Button>}
            {!again && look.approved && <Button variant="ghost" disabled={busy} onClick={() => void run(() => store.approve(look.id, false))}>{t('fashion.unapprove')}</Button>}
            {approved > 0 && <Button icon={Download} disabled={busy} onClick={save}>{t('fashion.save', { n: String(approved) })}</Button>}
            {approved === looks.length && !again && <Button variant="primary" icon={Clapperboard} onClick={() => store.go('film')}>{t('fashion.to_film')}</Button>}
            {!again && !look.approved && (
              <Button variant="primary" icon={Check} disabled={busy} onClick={() => void run(async () => { await store.approve(look.id, true); if (next) store.show(next.id); })}>{t('fashion.approve')}</Button>
            )}
            {!again && look.approved && next && <Button variant="primary" disabled={busy} onClick={() => store.show(next.id)}>{t('fashion.next')}</Button>}
          </>
        }
      >
        <ReviewPage looks={looks} look={look} />
        {redoing && <RedoDialog look={look} onClose={() => setRedoing(false)} />}
      </Panel>
    );
  }
  if (page === 'making' && looks.length > 0) {
    return (
      <Panel
        onBack={onBack}
        steps={header}
        say={working ? t('fashion.say_chat') : t('fashion.made', { n: String(made.length), total: String(looks.length) })}
        buttons={working ? stop : (
          <>
            {missing > 0 && <Button onClick={() => store.go('pick')}>{t('fashion.to_pick')}</Button>}
            {missing > 0 && <Button variant="primary" icon={Shirt} disabled={busy} onClick={make}>{t('fashion.go_on')}</Button>}
            {missing === 0 && <Button variant="primary" onClick={toReview}>{t('fashion.review_all')}</Button>}
          </>
        )}
      >
        <MakingPage looks={looks} />
      </Panel>
    );
  }
  return (
    <Panel
      onBack={onBack}
      steps={header}
      say={missing ? t('fashion.say_first') : looks.length ? t('fashion.say_all_made') : t('fashion.say_add')}
      buttons={missing || !made.length ? <Button variant="primary" icon={Shirt} disabled={busy || !missing || working} onClick={make}>{missing ? t('fashion.make', { n: String(missing) }) : t('fashion.make_none')}</Button> : <Button variant="primary" onClick={toReview}>{t('fashion.review_all')}</Button>}
    >
      <RamAdvice pack={view.pack} />
      <PickPage view={view} />
    </Panel>
  );
}

function StepTab({ n, label, on, disabled, onClick }: { n: number; label: string; on: boolean; disabled?: boolean; onClick: () => void }) {
  return (
    <li>
      <button type="button" disabled={disabled} aria-current={on ? 'step' : undefined} onClick={onClick} className={cn('inline-flex h-8 cursor-pointer items-center gap-2 rounded-lg px-2.5 text-[13px] font-medium disabled:cursor-default disabled:opacity-50', on ? 'bg-accent/10 text-accent' : 'text-text-secondary hover:bg-surface-tertiary', FOCUS)}>
        <span className={cn('grid size-5 place-items-center rounded-full text-[12px] font-semibold', on ? 'bg-accent-fill text-on-accent' : 'bg-surface-tertiary text-text-secondary')}>{n}</span>
        {label}
      </button>
    </li>
  );
}
