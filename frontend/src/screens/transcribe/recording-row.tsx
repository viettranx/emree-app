import { Check, Clock, Pause, Play, RotateCcw, Trash2, TriangleAlert, X } from 'lucide-react';
import { memo } from 'react';
import type { Item } from '../../api/localai/internal/workflows/transcribe';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { FailureCard } from '../../components/failure-card';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { ProgressBar } from '../../components/progress-bar';
import { StateIcon } from '../../components/state-icon';
import { formatDuration, formatMoment } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { formatPlace, tellWhy } from './recording-text';
import { useTranscripts, useTranscriptsStore } from './transcripts-context';

/** One recording, whatever it is doing. It listens to its own progress, so that only this row is drawn again. */
export const RecordingRow = memo(({ item }: { item: Item }) => {
  const { id, name, state, code, length_ms, created_at, doubts, lines } = item;
  const store = useTranscriptsStore();
  const { busy, run } = useAction();
  const facts = [
    formatDuration(length_ms / 1000),
    formatMoment(new Date(created_at).toISOString()),
    state === 'done' && lines === 0 && t('transcript.nothing'),
    state === 'done' && doubts > 0 && t('transcript.doubts', { n: String(doubts) }),
  ];
  return (
    <li className="border-t border-border py-3 first:border-t-0 first:pt-0 last:pb-0">
      <div className="flex min-w-0 items-center gap-3">
        <FileBadge name={name} />
        <div className="min-w-0 flex-1">
          <b className="block font-semibold [overflow-wrap:anywhere]">{name}</b>
          <span className="block text-caption text-text-muted">{facts.filter(Boolean).join(' · ')}</span>
          <Work item={item} />
        </div>
        <Actions item={item} />
      </div>
      {state === 'failed' && (
        <div className="mt-2.5">
          <FailureCard code={code} again={t('document.again')} other={{ title: t('transcript.failed'), text: tellWhy(code), again: code !== 'sound_gone' }}>
            <Button size="sm" icon={RotateCcw} loading={busy} onClick={() => void run(() => store.resume(id))}>{t('document.again')}</Button>
          </FailureCard>
        </div>
      )}
    </li>
  );
});

function Work({ item: { id, name, state, done_ms, length_ms, lines } }: { item: Item }) {
  const live = useTranscripts((now) => now.live[id]);
  if (state === 'done' || state === 'failed') return null;
  const running = state === 'running';
  const done = Math.max(done_ms, (running && live?.done) || 0);
  const percent = length_ms ? Math.min(100, Math.floor((done / length_ms) * 100)) : 0;
  const begun = done > 0 || lines > 0;
  const left = live?.left;
  const text = !running
    ? t(`transcript.${state === 'queued' || state === 'paused' ? state : 'interrupted'}_text`)
    : !live && !begun
      ? t('chat.loading_model')
      : [
          t('transcript.heard', { done: formatPlace(done), total: formatPlace(length_ms) }),
          typeof left === 'number' && t('document.left', { time: left < 60 ? t('time.under_minute') : t('document.about', { time: formatDuration(left) }) }),
        ].filter(Boolean).join(' · ');
  return (
    <div className="mt-1.5">
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1"><ProgressBar label={name} percent={running && !live && !begun ? null : percent} resting={state === 'paused' || state === 'interrupted'} /></div>
        {(live || percent > 0) && <b className="w-10 shrink-0 text-right text-[13px] tabular-nums">{percent}%</b>}
      </div>
      <p className="mt-1 text-caption tabular-nums text-text-secondary">{text}</p>
    </div>
  );
}

const LOOK = {
  queued: { icon: Clock, tone: 'info', label: 'transcript.queued_tip' },
  paused: { icon: Pause, tone: 'slow', label: 'document.paused' },
  interrupted: { icon: TriangleAlert, tone: 'slow', label: 'document.interrupted' },
  done: { icon: Check, tone: 'ready', label: 'transcript.done' },
  failed: { icon: X, tone: 'bad', label: 'transcript.failed' },
} as const;
const isKnown = (state: string): state is keyof typeof LOOK => state in LOOK;

function Actions({ item: { id, name, state, lines } }: { item: Item }) {
  const store = useTranscriptsStore();
  const live = useTranscripts((now) => now.live[id]);
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const look = isKnown(state) ? LOOK[state] : null;
  const remove = async () => {
    const yes = await confirm({ title: t('transcript.remove_title'), text: t('transcript.remove_text'), confirmLabel: t('document.remove'), danger: true });
    if (yes) void run(() => store.remove(id), t('transcript.removed'));
  };
  return (
    <div className="flex shrink-0 items-center gap-1">
      {look && <StateIcon icon={look.icon} tone={look.tone} label={t(look.label)} />}
      {(lines > 0 || live) && <Button size="sm" aria-label={t('transcript.open_of', { name })} onClick={() => void run(() => store.show(id))}>{t('transcript.open')}</Button>}
      {(state === 'paused' || state === 'interrupted') && <Button size="sm" variant="primary" icon={Play} loading={busy} onClick={() => void run(() => store.resume(id))}>{t('document.resume')}</Button>}
      {(state === 'running' || state === 'queued') && <IconButton size="sm" icon={Pause} label={t('document.pause')} disabled={busy} onClick={() => void run(() => store.pause(id))} />}
      <IconButton size="sm" icon={Trash2} label={t('document.remove')} disabled={busy} onClick={() => void remove()} />
    </div>
  );
}
