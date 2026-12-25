import { Check, ChevronDown, CircleStop, Clock, Pause, Play, RotateCcw, Trash2, TriangleAlert, X } from 'lucide-react';
import { memo } from 'react';
import type { Item } from '../../api/localai/internal/workflows/translate';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { FailureCard } from '../../components/failure-card';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { ProgressBar } from '../../components/progress-bar';
import { StateIcon } from '../../components/state-icon';
import { cn } from '../../lib/class-names';
import { formatBytes, formatDuration, formatMoment } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useChat } from '../chat/chat-context';
import { DocumentResult } from './document-result';
import type { Live } from './document-store';
import { tellLanguages } from './languages';
import { tellReason } from './problem-text';
import { useDocuments, useDocumentStore } from './translate-context';

/** One document, whatever it is doing. It listens to its own progress, so that only this row is drawn again. */
export const DocumentRow = memo(({ item }: { item: Item }) => {
  const { id, name, size, state, code, created_at } = item;
  const open = useDocuments((now) => now.open === id) && state === 'done';
  const reason = tellReason(code);
  return (
    <li className="border-t border-border py-3 first:border-t-0 first:pt-0 last:pb-0">
      <div className="flex min-w-0 items-center gap-3">
        <FileBadge name={name} />
        <div className="min-w-0 flex-1">
          <b className="block font-semibold [overflow-wrap:anywhere]">{name}</b>
          <span className="block text-caption text-text-muted">{[tellLanguages(item), formatBytes(size), formatMoment(created_at)].join(' · ')}</span>
          <Work item={item} />
        </div>
        <Actions item={item} open={open} />
      </div>
      {state === 'failed' && (
        <div className="mt-2.5">
          <FailureCard code={code} again={t('document.again')} other={{ title: t('translate.failed_title'), ...reason }}>
            <Again item={item} />
          </FailureCard>
        </div>
      )}
      {open && <DocumentResult run={id} />}
    </li>
  );
});

function Work({ item: { id, name, state, progress } }: { item: Item }) {
  const live = useDocuments((now) => now.live[id]);
  const leaving = useDocuments((now) => now.leaving[id] ?? false);
  const loading = useChat((now) => now.engine?.phase === 'starting');
  if (state !== 'running' && state !== 'queued' && state !== 'paused' && state !== 'interrupted') return null;
  const running = state === 'running';
  const percent = Math.floor(Math.max(progress, (running && live?.fraction) || 0) * 100);
  const text = running ? tellRunning(live, leaving, loading) : t(`document.${state}_text`, { percent: String(percent) });
  return (
    <div className="mt-1.5">
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1"><ProgressBar label={name} percent={running && !live && percent === 0 ? null : percent} resting={state === 'paused' || state === 'interrupted'} /></div>
        {(running || percent > 0) && <b className="w-10 shrink-0 text-right text-[13px] tabular-nums">{percent}%</b>}
      </div>
      <p className="mt-1 text-caption tabular-nums text-text-secondary">{text}</p>
    </div>
  );
}

function tellRunning(live: Live | undefined, leaving: boolean, loading: boolean): string {
  if (leaving) return t('document.leaving');
  if (!live) return t(loading ? 'chat.loading_model' : 'document.preparing');
  const { done, total, left, problems } = live;
  return [
    t('document.paragraphs', { done: String(done), total: String(total) }),
    left !== null && t('document.left', { time: left < 60 ? t('time.under_minute') : t('document.about', { time: formatDuration(left) }) }),
    problems > 0 && t('document.problems', { n: String(problems) }),
  ].filter(Boolean).join(' · ');
}

const LOOK = {
  queued: { icon: Clock, tone: 'info', label: 'document.queued_tip' },
  paused: { icon: Pause, tone: 'slow', label: 'document.paused' },
  interrupted: { icon: TriangleAlert, tone: 'slow', label: 'document.interrupted' },
  done: { icon: Check, tone: 'ready', label: 'document.done' },
  failed: { icon: X, tone: 'bad', label: 'translate.failed_title' },
  cancelled: { icon: CircleStop, tone: 'info', label: 'document.cancelled' },
} as const;

const isKnown = (state: string): state is keyof typeof LOOK => state in LOOK;

function Actions({ item, open }: { item: Item; open: boolean }) {
  const { id, name, state, progress } = item;
  const store = useDocumentStore();
  const confirm = useConfirm();
  const leaving = useDocuments((now) => now.leaving[id] ?? false);
  const { busy, run } = useAction();
  const look = isKnown(state) ? LOOK[state] : null;
  const active = state === 'running' || state === 'queued';
  const resting = state === 'paused' || state === 'interrupted';

  const cancel = async () => {
    const yes = await confirm({ title: t('document.cancel_title'), text: t('document.cancel_text'), confirmLabel: t('document.cancel'), cancelLabel: t('document.keep'), danger: true });
    if (yes) void run(() => store.cancel(id));
  };
  const remove = async () => {
    const yes = await confirm({ title: t('document.remove_title'), text: t('document.remove_text'), confirmLabel: t('document.remove'), danger: true });
    if (yes) void run(() => store.remove(id), t('document.removed'));
  };
  return (
    <div className="flex shrink-0 items-center gap-1">
      {look && <StateIcon icon={look.icon} tone={look.tone} label={t(look.label)} />}
      {state === 'done' && (
        <Button size="sm" aria-expanded={open} aria-label={t('document.result_of', { name })} onClick={() => store.toggle(id)}>
          <span className="inline-flex items-center gap-1.5">
            {t('document.result')}
            <ChevronDown className={cn('size-3.5 transition-transform', open && 'rotate-180')} aria-hidden />
          </span>
        </Button>
      )}
      {resting && <Button size="sm" variant="primary" icon={Play} loading={busy} onClick={() => void run(() => store.resume(id))}>{t('document.resume')}</Button>}
      {active && <IconButton size="sm" icon={Pause} label={t('document.pause')} disabled={busy || leaving} onClick={() => void run(() => store.pause(id))} />}
      {active && <IconButton size="sm" icon={X} label={t('document.cancel')} disabled={busy} onClick={() => void (progress > 0 || state === 'running' ? cancel() : run(() => store.cancel(id)))} />}
      {!active && <IconButton size="sm" icon={Trash2} label={t('document.remove')} disabled={busy} onClick={() => void remove()} />}
    </div>
  );
}

function Again({ item: { id } }: { item: Item }) {
  const store = useDocumentStore();
  const { busy, run } = useAction();
  return <Button size="sm" icon={RotateCcw} loading={busy} onClick={() => void run(() => store.resume(id))}>{t('document.again')}</Button>;
}
