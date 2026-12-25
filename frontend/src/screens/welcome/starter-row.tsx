import { Clock, Lock, Sparkles } from 'lucide-react';
import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import { Pill } from '../../components/pill';
import { cn } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { FitIcon } from '../models/fit-icon';
import { tellFit, tellLowest } from '../models/fit-text';
import { ModelLogo } from '../models/model-logo';

type Props = { model: Model; best: boolean; chosen: boolean; onChoose: () => void };

/** One model to start with. A model that is too much for this machine can be read about but not chosen. */
export function StarterRow({ model, best, chosen, onChoose }: Props) {
  const { name, family, label, size, fit } = model;
  const off = fit.status === Status.Locked;
  return (
    <label
      className={cn(
        'flex min-w-0 items-center gap-3.5 rounded-xl border p-3 transition-colors has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent',
        off ? 'cursor-not-allowed border-dashed border-locked/40 bg-locked/5' : 'cursor-pointer bg-surface-primary hover:border-text-muted dark:bg-surface-secondary',
        !off && (chosen ? 'border-accent bg-accent/5 dark:bg-accent/8' : 'border-border'),
      )}
    >
      <input type="radio" name="starter" className="sr-only" checked={chosen} disabled={off} onChange={onChoose} />
      <span className={cn(off && 'opacity-45 grayscale')}><ModelLogo family={family} /></span>
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <b className={cn('text-[14.5px] font-semibold', off && 'text-text-secondary')}>{name}</b>
          <Pill>{formatBytes(size)}</Pill>
          {best && <Pill icon={Sparkles} tone="ready">{t('welcome.best')}</Pill>}
          {!off && fit.status === Status.Slow && <Pill icon={Clock} tone="slow">{t('fit.slow')}</Pill>}
        </span>
        <span className="mt-0.5 block text-[13px] leading-5 text-text-secondary">{off ? (tellLowest(fit) ?? tellFit(fit)) : t(`welcome.tier_${tierOf(model)}`)}</span>
        <span className="sr-only">{label}</span>
      </span>
      {off ? (
        <Pill icon={Lock} tone="locked">{t('welcome.too_big')}</Pill>
      ) : (
        <>
          <FitIcon model={model} />
          <span className={cn('grid size-[18px] shrink-0 place-items-center rounded-full border-[1.5px]', chosen ? 'border-accent-fill bg-accent-fill text-on-accent' : 'border-text-muted')} aria-hidden>
            {chosen && <span className="size-2 rounded-full bg-current" />}
          </span>
        </>
      )}
    </label>
  );
}

const tierOf = ({ tier }: Model) => (tier >= 3 ? 'high' : tier === 2 ? 'middle' : 'light');
