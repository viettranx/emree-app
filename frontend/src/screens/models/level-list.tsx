import { ChevronRight, HardDrive, MemoryStick, Package } from 'lucide-react';
import { useId, useState, type ReactNode } from 'react';
import type { Model } from '../../api/localai/internal/models';
import { Pill } from '../../components/pill';
import { cn, FOCUS } from '../../lib/class-names';
import { formatBytes, formatMemory } from '../../lib/format';
import { t } from '../../lib/translate';
import { DownloadPanel } from './download-panel';
import { FitIcon } from './fit-icon';
import { ModelActions, type Role } from './model-actions';
import { useModels } from './models-context';
import { progressOf } from './models-store';

/** The number after the Q says how many bits are left of each value: more is closer to the original. */
function levelOf({ quant, own_engine }: Model): 'tiny' | 'small' | 'middle' | 'large' | 'fast' {
  if (own_engine) return 'fast';
  const bits = Number(/\d+/.exec(quant)?.[0] ?? 4);
  return bits <= 3 ? 'tiny' : bits <= 5 ? 'small' : bits <= 7 ? 'middle' : 'large';
}

type Props = { levels: Model[]; shown: string; role: Role; /** What can be done with the shown level. */ children: ReactNode };

/** The foot of a family card: every compression level behind "Nâng cao", and on the same line what can be done with the shown one. */
export function LevelList({ levels, shown, role, children }: Props) {
  const [open, setOpen] = useState(false);
  const list = useId();
  return (
    <div className="mt-auto border-t border-border pt-2.5">
      <div className="flex min-h-8 flex-wrap items-center gap-x-3 gap-y-2">
        <button type="button" aria-expanded={open} aria-controls={open ? list : undefined} onClick={() => setOpen(!open)} className={cn('inline-flex cursor-pointer items-center gap-1.5 rounded text-[12.5px] font-medium text-text-secondary hover:text-text-primary', FOCUS)}>
          <ChevronRight className={cn('size-3 shrink-0 transition-transform duration-200', open && 'rotate-90')} aria-hidden />
          {t('models.advanced')}
        </button>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2 empty:hidden">{children}</div>
      </div>
      {open && (
        <div id={list} className="animate-overlay-in">
          {levels.length > 1 && <p className="mt-2 text-caption text-text-muted">{t('models.levels_text')}</p>}
          <ul className="mt-2 flex flex-col gap-2">
            {levels.map((model) => <Level key={model.id} model={model} shown={model.id === shown} role={role} />)}
          </ul>
        </div>
      )}
    </div>
  );
}

function Level({ model, shown, role }: { model: Model; shown: boolean; role: Role }) {
  const progress = useModels((state) => progressOf(state, model));
  const level = levelOf(model);
  return (
    <li aria-label={model.quant} className="flex min-w-0 flex-col gap-2 rounded-lg border border-border px-3 py-2.5">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <b className="block text-[13px] font-semibold">{t(`models.level_${level}`)}</b>
          <span className="block text-caption text-text-muted">{t(model.broken ? 'models.broken' : shown ? 'models.level_shown' : `models.level_${level}_text`)}</span>
        </div>
        <FitIcon model={model} />
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        <Pill icon={Package}>{model.quant}</Pill>
        <Pill icon={HardDrive}>{formatBytes(model.size)}</Pill>
        {model.fit.need > 0 && <Pill icon={MemoryStick}>{t('models.need_memory', { size: formatMemory(model.fit.need + model.fit.in_ram) })}</Pill>}
        {!shown && !progress && <span className="ml-auto flex flex-wrap items-center justify-end gap-2 empty:hidden"><ModelActions model={model} role={role} /></span>}
      </div>
      {!shown && progress && <DownloadPanel model={model} progress={progress} />}
    </li>
  );
}
