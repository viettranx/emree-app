import { HardDrive, Zap } from 'lucide-react';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { Fold } from '../../components/fold';
import { Pill } from '../../components/pill';
import { cn } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';

type Props = { fast: Model; /** What is downloaded without it. */ usual: Model | undefined; on: boolean; onSwitch: (on: boolean) => void };

/** Offers the model that brings a faster engine for this card. Go only lists it where it is made for the card. */
export function FastOffer({ fast, usual, on, onSwitch }: Props) {
  const more = fast.size - (usual?.size ?? 0);
  return (
    <>
      <section aria-label={t('fast.title')} className={cn('flex items-center gap-3.5 rounded-[var(--radius-panel)] border bg-surface-secondary px-4 py-3.5 shadow-[var(--shadow-1)]', on ? 'border-accent' : 'border-border')}>
        <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent/10 text-accent"><Zap className="size-5" aria-hidden /></span>
        <div className="min-w-0 flex-1">
          <b className="block font-semibold">{t(on ? 'fast.chosen' : 'fast.offer')}</b>
          <p className="text-[13px] text-text-secondary">{t(on ? 'fast.chosen_text' : 'fast.offer_text')}</p>
          <span className="mt-1.5 flex flex-wrap gap-1.5">
            {on ? <Pill icon={HardDrive}>{t('fast.all', { size: formatBytes(fast.size) })}</Pill> : more > 0 && <Pill icon={HardDrive}>{t('fast.more', { size: formatBytes(more) })}</Pill>}
            <Pill>{t('fast.optional')}</Pill>
          </span>
        </div>
        <Button size="sm" aria-pressed={on} onClick={() => onSwitch(!on)}>{t(on ? 'fast.drop' : 'fast.take')}</Button>
      </section>
      <Fold title={t('models.advanced')}>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-[13px]">
          {(['card', 'system', 'model', 'speed', 'terms'] as const).map((what) => (
            <div key={what} className="contents"><dt className="text-text-secondary">{t(`fast.${what}`)}</dt><dd>{t(`fast.${what}_text`)}</dd></div>
          ))}
        </dl>
      </Fold>
    </>
  );
}
