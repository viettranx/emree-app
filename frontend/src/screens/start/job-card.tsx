import { Check, CircleAlert, Cog, Download } from 'lucide-react';
import type { ReactNode } from 'react';
import type { Model } from '../../api/localai/internal/models';
import { Pill } from '../../components/pill';
import { cn, FOCUS } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { ModelLogo } from '../models/model-logo';
import type { Role } from '../models/model-actions';
import { isRole, LOOKS, type Job, type Look, type Step } from './jobs';

/** The model a kind of work uses: ready, here but this version cannot run it, to be fetched, or none that suits this machine. Null while unknown. */
export type JobModel = { state: 'ready' | 'idle' | 'needed'; model: Model } | { state: 'none' } | null;

type Props = { job: Job; look: Look; modelFor: (role: Role) => JobModel; onOpen?: () => void; /** Why this system cannot do the job, when it is not only a matter of time. */ why?: string };

const CARD = 'flex min-w-0 flex-col overflow-hidden rounded-[var(--radius-panel)] border bg-surface-primary text-left dark:bg-surface-secondary';

/** One job: what the person gets, and below it which model does which step. Without onOpen this version cannot do it yet. */
export function JobCard({ job, look, modelFor, onOpen, why }: Props) {
  const { icon: Icon, title, text, gives, steps, bigCard } = job;
  const needed = !!onOpen && steps.some(({ by }) => isRole(by) && modelFor(by)?.state === 'needed');
  const content = (
    <>
      <span className="flex w-full flex-1 flex-col p-4">
        <span className="mb-3 flex w-full items-start justify-between gap-2">
          <span className={cn('grid size-11 place-items-center rounded-xl transition-colors duration-150', LOOKS[look].tile, onOpen && LOOKS[look].hover)}>
            <Icon className="size-5" aria-hidden />
          </span>
          {!onOpen && <Pill>{why ?? t('welcome.soon')}</Pill>}
        </span>
        <b className="text-[15.5px] font-semibold leading-snug">{t(title)}</b>
        <span className="mb-3 mt-1 text-[13px] leading-5 text-text-secondary">{t(text)}</span>
        <span className="mt-auto flex flex-wrap gap-1.5">
          {gives.map((one) => <Pill key={one}>{t(one)}</Pill>)}
          {bigCard && <Pill icon={CircleAlert}>{t('job.needs_card')}</Pill>}
        </span>
      </span>
      <span role="list" aria-label={t('job.steps')} className={cn('flex w-full flex-col gap-2 border-t px-4 py-2.5 text-caption', needed ? 'border-info/25 bg-info/12 text-info dark:bg-info/7' : 'border-border text-text-secondary')}>
        {steps.map((step, i) => <StepRow key={step.label} step={step} last={i === steps.length - 1} modelFor={modelFor} planned={!onOpen} />)}
      </span>
    </>
  );
  if (!onOpen) return <div className={cn(CARD, 'border-border')}>{content}</div>;
  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn('group cursor-pointer shadow-[var(--shadow-1)] transition-[border-color,box-shadow] duration-150 hover:shadow-[var(--shadow-2)]', CARD, needed ? 'border-info/35 hover:border-info' : 'border-border hover:border-text-muted', FOCUS)}
    >
      {content}
    </button>
  );
}

function StepRow({ step: { label, by }, last, modelFor, planned }: { step: Step; last: boolean; modelFor: Props['modelFor']; planned: boolean }) {
  const own = isRole(by) ? modelFor(by) : null;
  const model = own && own.state !== 'none' ? own.model : null;
  const family = typeof by === 'object' ? by.family : model?.family;
  const name = typeof by === 'object' ? by.name : by === 'app' ? t('step.app') : by === 'macos' ? t('step.macos') : (model?.name ?? (own && !planned ? t('job.no_model') : t(`step.${by}_model`)));
  let mark: ReactNode = null;
  if (by === 'app' || by === 'macos') mark = <Plate><Cog className="size-3.5" aria-hidden /></Plate>;
  else if (family) mark = <ModelLogo family={family} size="xs" />;
  else mark = <Plate><CircleAlert className="size-3.5" aria-hidden /></Plate>;
  return (
    <span role="listitem" className="relative flex items-start gap-2">
      {/* The line leads from one step to the next. */}
      {!last && <span aria-hidden className="absolute -bottom-2 left-[9.5px] top-5 w-px bg-border" />}
      {mark}
      <span className="flex min-w-0 flex-1 flex-wrap justify-between gap-x-3 leading-5">
        <span>{t(label)}</span>
        <b className={cn('font-medium', !own || planned ? 'text-text-primary' : '')}>{name}</b>
      </span>
      {!planned && own?.state === 'needed' && (
        <span className="inline-flex h-5 shrink-0 items-center gap-1 tabular-nums">{formatBytes(own.model.size)}<Download className="size-3.5" role="img" aria-label={t('job.needs', { size: formatBytes(own.model.size) })} /></span>
      )}
      {!planned && own?.state === 'ready' && (
        <span role="img" aria-label={t('job.ready')} data-tip={t('job.ready')} className="grid h-5 shrink-0 place-items-center"><Check className="size-3.5 text-success" aria-hidden /></span>
      )}
    </span>
  );
}

const Plate = ({ children }: { children: ReactNode }) => <span className="grid size-5 shrink-0 place-items-center rounded-[5px] bg-surface-tertiary text-text-secondary">{children}</span>;
