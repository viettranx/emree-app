import { Check, Gem, HardDrive, Hourglass, Lock, Mic, Scale, Star, Zap } from 'lucide-react';
import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import { Pill } from '../../components/pill';
import { cn } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { DownloadPanel, DownloadRing } from './download-panel';
import { mainLevel } from './families';
import { FitIcon } from './fit-icon';
import { tellLowest, tellReason } from './fit-text';
import { ModelActions, type Role } from './model-actions';
import { LevelList } from './level-list';
import { makerOf, ModelLogo } from './model-logo';
import { useModels } from './models-context';
import { progressOf } from './models-store';

const TIERS = [Zap, Zap, Scale, Gem];

/** One family of models. It shows the level that matters now; the other levels are behind "Nâng cao". */
export function FamilyCard({ levels, role, suggested = false }: { levels: Model[]; role: Role; suggested?: boolean }) {
  // Only the id is watched, so a new piece of a download draws just the card it belongs to.
  const id = useModels((state) => mainLevel(levels, role, (model) => progressOf(state, model) !== null).id);
  const model = levels.find((level) => level.id === id);
  const progress = useModels((state) => (model ? progressOf(state, model) : null));
  if (!model) return null;
  const { fit, family, name, installed } = model;
  const locked = fit.status === Status.Locked;
  const used = model.used_for.includes(role);
  const need = tellLowest(fit);
  return (
    <article
      aria-label={name}
      className={cn(
        'flex min-w-0 flex-col gap-3 rounded-xl border p-3.5',
        locked ? 'border-locked/30 bg-locked/7' : cn('bg-surface-primary dark:bg-surface-secondary', suggested ? 'border-accent/60 shadow-[var(--shadow-1)]' : 'border-border'),
      )}
    >
      <div className="flex min-w-0 items-start gap-3.5">
        {progress ? <DownloadRing progress={progress}><ModelLogo family={family} round /></DownloadRing> : <ModelLogo family={family} dim={locked} />}
        <div className="min-w-0 flex-1">
          <h3 className={cn('flex items-center gap-1.5 text-[14.5px] font-semibold leading-snug', locked && 'text-text-secondary')}>
            <span className="min-w-0">{name}</span>
            {suggested && <Star className="size-3.5 shrink-0 fill-current! text-accent" aria-hidden />}
          </h3>
          <p className="text-caption text-text-muted">{suggested ? `${t('models.suggested')} · ${makerOf(family)}` : makerOf(family)}</p>
          <div className="mt-2 flex flex-wrap items-center gap-1.5">
            <Pill icon={TIERS[model.tier] ?? Scale} tip={model.measured ? undefined : t('models.not_measured')}>{model.label}</Pill>
            <Pill icon={HardDrive}>{formatBytes(model.size)}</Pill>
            {model.voice && model.hears && <Pill icon={Mic} tone="ready">{t('models.used_hear')}</Pill>}
            {used ? <Pill icon={Check} tone="ready">{t(`models.used_${role}`)}</Pill> : installed && <Pill icon={Check}>{t('models.installed')}</Pill>}
            {!locked && !installed && !model.offered && <Pill icon={Hourglass} tone="info">{t('fit.checking')}</Pill>}
            {need && <Pill icon={Lock} tone="locked">{need}</Pill>}
          </div>
          {model.voice && <p className="mt-2 text-caption text-text-secondary">{t('models.voice_text')}</p>}
          {locked && !need && <p className="mt-2 text-caption text-text-secondary">{fit.reasons.map(tellReason).join(' ')}</p>}
        </div>
        <FitIcon model={model} />
      </div>
      {progress && <DownloadPanel model={model} progress={progress} />}
      {suggested && !model.measured && <p className="text-caption text-text-muted">{t('models.not_measured')}</p>}
      <LevelList levels={levels} shown={id} role={role}>{!progress && <ModelActions model={model} role={role} prominent={suggested} />}</LevelList>
    </article>
  );
}
