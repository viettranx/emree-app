import { HardDrive, Info } from 'lucide-react';
import { Progress, State } from '../../api/localai/internal/downloads';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { DownloadPanel, DownloadRing } from '../models/download-panel';
import { ModelLogo } from '../models/model-logo';
import { StarterRow } from './starter-row';
import type { Starters } from './starters';
import { StepHead } from './step-head';

type Props = {
  starters: Starters;
  chosen: Model | undefined;
  onChoose: (id: string) => void;
  showAll: boolean;
  onShowAll: () => void;
  roomy: boolean;
  diskFree: number;
};

export function ChooseModel({ starters: { best, shown, all }, chosen, onChoose, showAll, onShowAll, roomy, diskFree }: Props) {
  const rows = showAll ? all : shown;
  return (
    <>
      <StepHead title={t('welcome.model_title')} text={t('welcome.model_text')} />
      {!best && <Note tone="warn" icon={Info} title={t('welcome.none_fits')}>{t('welcome.none_fits_text')}</Note>}
      {!roomy && chosen && <Note tone="err" icon={HardDrive} title={t('welcome.disk_title')}>{t('welcome.disk_text', { need: formatBytes(chosen.size), free: formatBytes(diskFree) })}</Note>}
      <fieldset className="flex min-w-0 flex-col gap-2">
        <legend className="sr-only">{t('welcome.model_title')}</legend>
        {rows.map((model) => <StarterRow key={model.id} model={model} best={model === best} chosen={model === chosen} onChoose={() => onChoose(model.id)} />)}
      </fieldset>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <p className="min-w-0 flex-1 text-caption text-text-muted">{t('welcome.terms')}</p>
        {!showAll && all.length > shown.length && <Button size="sm" onClick={onShowAll}>{t('welcome.show_all', { n: String(all.length) })}</Button>}
      </div>
    </>
  );
}

/** One panel from the first byte to the finished model. Only what is inside changes, so nothing jumps. progress is null when it is on the machine. */
export function YourModel({ model, progress, engineReady }: { model: Model; progress: Progress | null; engineReady: boolean }) {
  const title = !progress ? t(engineReady ? 'welcome.ready_title' : 'welcome.ready_no_engine') : t(progress.state === State.Failed ? 'welcome.getting_failed' : 'welcome.getting_title', { name: model.name });
  return (
    <>
      <StepHead title={title} text={t(progress ? 'welcome.getting_text' : 'welcome.ready_text')} />
      <section className="flex min-h-[160px] items-center gap-4 rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary">
        <DownloadRing progress={progress ?? new Progress({ id: model.id, state: State.Done })}><ModelLogo family={model.family} round /></DownloadRing>
        <div className="min-w-0 flex-1">
          {progress ? <DownloadPanel model={model} progress={progress} /> : (
            <div className="animate-fade-in px-3" role="status">
              <b className="block text-[15.5px] font-semibold">{model.name}</b>
              <span className="text-[13px] text-text-secondary">{t('models.installed')}</span>
            </div>
          )}
        </div>
      </section>
      {!progress && !engineReady && <Note tone="warn" icon={Info} title={t('models.no_engine_title')}>{t('start.no_engine_text')}</Note>}
    </>
  );
}
