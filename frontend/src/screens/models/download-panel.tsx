import { Check, Clock, Pause, Play, RotateCcw, WifiOff, X, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { Code, State, type Progress } from '../../api/localai/internal/downloads';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { cn } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { downloadFacts, percentOf, tellDownload } from './download-text';
import { useModelsStore } from './models-context';

type Look = { ring: string; badge?: string; icon?: LucideIcon; motion?: string };
const WARN = { ring: 'stroke-warning', badge: 'bg-warning text-surface-primary' };

function lookOf({ state, code }: Progress): Look {
  switch (state) {
    case State.Queued:
    case State.Running:
    case State.Importing:
    case State.Checking:
      return { ring: 'stroke-accent' };
    case State.Waiting:
      return { ...WARN, icon: code === Code.NoNetwork ? WifiOff : Clock, motion: 'animate-pulse' };
    case State.Paused:
      return { ...WARN, icon: Pause };
    case State.Done:
      return { ring: 'stroke-success', badge: 'bg-success text-surface-primary', icon: Check, motion: 'animate-check-pop' };
    default:
      return { ring: 'stroke-error', badge: 'bg-error text-surface-primary', icon: X };
  }
}

/** The model's logo inside its own progress ring; a badge comes only when it stands still or is finished. */
export function DownloadRing({ progress, children }: { progress: Progress; children: ReactNode }) {
  const { ring, badge, icon: Icon, motion } = lookOf(progress);
  const checking = progress.state === State.Checking;
  const percent = checking || progress.state === State.Done ? 100 : percentOf(progress);
  return (
    <div
      role="progressbar"
      aria-label={tellDownload(progress).title}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent ?? undefined}
      className="relative grid size-[72px] shrink-0 place-items-center"
    >
      <svg viewBox="0 0 100 100" className={cn('absolute inset-0 size-full -rotate-90', percent === null && 'ring-spin')} aria-hidden>
        <circle cx="50" cy="50" r="46" fill="none" strokeWidth="6" className="stroke-text-muted/20" />
        <circle cx="50" cy="50" r="46" fill="none" strokeWidth="6" pathLength="100" strokeLinecap="round" strokeDasharray={`${percent ?? 28} 100`} className={cn('ring-bar', ring, percent === 0 && 'opacity-0')} />
      </svg>
      {children}
      {checking && (
        <i className="absolute size-[62%] overflow-hidden rounded-full" aria-hidden>
          <i className="absolute inset-x-0 top-0 h-1/3 animate-scan bg-gradient-to-b from-transparent via-accent/45 to-transparent" />
        </i>
      )}
      {Icon && (
        <span className={cn('absolute bottom-0 right-0 grid size-6 place-items-center rounded-full border-2 border-surface-primary dark:border-surface-secondary', badge)}>
          <Icon className={cn('size-3', motion)} aria-hidden />
        </span>
      )}
    </div>
  );
}

const STOPPABLE: State[] = [State.Queued, State.Running, State.Waiting, State.Checking];

/** What a download is doing, how far it is, and what the person can do about it. */
export function DownloadPanel({ model, progress }: { model: Pick<Model, 'id' | 'name'>; progress: Progress }) {
  const store = useModelsStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const { title, text } = tellDownload(progress);
  const percent = percentOf(progress);
  const { state, code, bytes_done } = progress;
  const moving = STOPPABLE.includes(state);

  const cancel = async () => {
    const lost = bytes_done > 0;
    if (lost) {
      const yes = await confirm({
        title: t('download.cancel_title', { name: model.name }),
        text: t('download.cancel_text', { size: formatBytes(bytes_done) }),
        confirmLabel: t('download.cancel'),
        cancelLabel: t('download.keep'),
        danger: true,
      });
      if (!yes) return;
    }
    void run(() => store.cancel(model.id));
  };

  return (
    <div className="min-w-0 rounded-lg bg-surface-tertiary/50 px-3 py-2.5">
      <div className="flex items-baseline gap-3">
        <b className="min-w-0 flex-1 text-[13.5px] font-semibold" role="status">{title}</b>
        {percent !== null && state !== State.Done && state !== State.Checking && <b className="shrink-0 text-[15px] font-semibold tabular-nums">{percent}%</b>}
      </div>
      <p className="mt-0.5 flex flex-wrap gap-x-3 text-caption tabular-nums text-text-secondary">
        {downloadFacts(progress).map((fact, i) => <span key={i}>{fact}</span>)}
      </p>
      <p className="mt-1 text-caption text-text-secondary">{text}</p>
      <div className="mt-2.5 flex flex-wrap gap-2 empty:hidden">
        {moving && <Button size="sm" icon={Pause} disabled={busy} onClick={() => void run(() => store.pause(model.id))}>{t('download.pause')}</Button>}
        {state === State.Paused && <Button size="sm" variant="primary" icon={Play} disabled={busy} onClick={() => void run(() => store.resume(model.id))}>{t('download.resume')}</Button>}
        {state === State.Failed && code !== Code.NotListed && (
          <Button size="sm" variant="primary" icon={RotateCcw} disabled={busy} onClick={() => void run(() => store.resume(model.id))}>{t('download.retry')}</Button>
        )}
        {(moving || state === State.Paused || state === State.Failed) && <Button size="sm" icon={X} disabled={busy} onClick={() => void cancel()}>{t('download.cancel')}</Button>}
      </div>
    </div>
  );
}
