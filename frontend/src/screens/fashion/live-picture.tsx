import { Check, Circle, Clapperboard, Clock, LoaderCircle, Paintbrush, Shirt } from 'lucide-react';
import type { Moved } from '../../api/localai/internal/fashion';
import { cn } from '../../lib/class-names';
import { t, type TextKey } from '../../lib/translate';
import { useFashion } from './fashion-context';

const STAGES: { stage: string; label: TextKey }[] = [
  { stage: 'load', label: 'fashion.stage_load' },
  { stage: 'read', label: 'fashion.stage_read' },
  { stage: 'draw', label: 'fashion.stage_draw' },
  { stage: 'finish', label: 'fashion.stage_finish' },
];

/** What is made: a picture of an outfit, a clip, or a picture from words. All go through the same stages, some under other names. */
export type Work = 'dress' | 'film' | 'draw';
const ICONS = { dress: Shirt, film: Clapperboard, draw: Paintbrush };
const OTHER: Record<Work, Record<string, TextKey>> = { dress: {}, film: { read: 'fashion.film_read', draw: 'fashion.film_draw' }, draw: { read: 'picture.stage_read' } };
const labelOf = (stage: string, label: TextKey, work: Work): TextKey => OTHER[work][stage] ?? label;

export function Stages({ now, work = 'dress' }: { now: Moved; work?: Work }) {
  const at = STAGES.findIndex(({ stage }) => stage === now.stage);
  return (
    <ol className="flex flex-wrap items-center gap-x-5 gap-y-1.5 text-[13px]" aria-label={t('fashion.stages')}>
      {STAGES.map(({ stage, label }, i) => {
        const Icon = i < at ? Check : i === at ? LoaderCircle : Circle;
        return (
          <li key={stage} aria-current={i === at ? 'step' : undefined} className={cn('flex items-center gap-1.5', i === at ? 'font-semibold' : i < at ? 'text-text-secondary' : 'text-text-muted')}>
            <Icon className={cn('size-3.5', i < at && 'text-success', i === at && 'animate-spin text-info motion-reduce:animate-none')} aria-hidden />
            {t(labelOf(stage, label, work))}
          </li>
        );
      })}
    </ol>
  );
}

/** What there is to see of a picture that is waited for: its turn, the work before the first step, then a clearer preview with every step. */
export function LivePicture({ id, small = false, whole = false, work = 'dress' }: { id: string; small?: boolean; /** Of an unknown shape: nothing is cut off. */ whole?: boolean; work?: Work }) {
  const now = useFashion((state) => state.now);
  const preview = useFashion((state) => state.preview);
  const mine = now.id === id;
  if (!mine || preview?.id !== id) {
    const Icon = mine ? ICONS[work] : Clock;
    const stage = STAGES.find((one) => one.stage === now.stage);
    return (
      <span className={cn('absolute inset-0 grid place-items-center p-2 text-center', mine && 'animate-pulse motion-reduce:animate-none')}>
        <span className="flex flex-col items-center gap-2 text-[13px] text-text-secondary">
          <Icon className={cn('size-5', mine ? 'text-accent' : 'text-text-muted')} aria-hidden />
          {!small && t(!mine ? 'fashion.waits' : stage ? labelOf(stage.stage, stage.label, work) : 'fashion.nothing_yet')}
        </span>
      </span>
    );
  }
  const drawing = now.stage === 'draw' && now.step < now.of;
  return (
    <>
      <img src={preview.url} alt={t('fashion.preview')} draggable={false} className={cn('absolute inset-0 size-full', whole ? 'object-contain' : 'object-cover')} />
      {!small && (
        <span className="absolute inset-x-2 bottom-2 flex flex-col gap-1.5 rounded-lg bg-black/70 px-2.5 py-2 text-[12px] text-white">
          <span className="flex items-center gap-1.5">
            <LoaderCircle className="size-3 animate-spin motion-reduce:animate-none" aria-hidden />
            {drawing ? t(work === 'film' ? 'fashion.film_step_of' : 'fashion.step_of', { step: String(now.step), of: String(now.of) }) : t('fashion.finishing')}
          </span>
          <span className="h-1 overflow-hidden rounded-full bg-white/25">
            <span className="block h-full rounded-full bg-white transition-[width] duration-300 motion-reduce:transition-none" style={{ width: `${drawing ? (100 * now.step) / now.of : 100}%` }} />
          </span>
        </span>
      )}
    </>
  );
}
