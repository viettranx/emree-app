import { ArrowRight, Download } from 'lucide-react';
import { use } from 'react';
import { State } from '../../api/localai/internal/downloads';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { Pill } from '../../components/pill';
import { formatBytes } from '../../lib/format';
import { OpenModels } from '../../lib/open-models';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { tellDownload } from '../models/download-text';
import { ModelLogo } from '../models/model-logo';
import { useModels, useModelsStore } from '../models/models-context';
import { progressOf } from '../models/models-store';

/** Nothing works without a model, so getting the one for this machine is the one thing to do. */
export function FirstStep({ model }: { model: Model | undefined }) {
  const openModels = use(OpenModels);
  const store = useModelsStore();
  const { busy, run } = useAction();
  const progress = useModels((state) => (model ? progressOf(state, model) : null));
  const get = (id: string) =>
    run(async () => {
      await store.download(id);
      openModels(); // the download is shown there
    });
  const moving = progress && progress.state !== State.Done;
  return (
    <section aria-labelledby="first-step" className="flex flex-wrap items-center gap-4 rounded-[var(--radius-panel)] border border-info/35 bg-info/7 p-5">
      {model && <ModelLogo family={model.family} />}
      <div className="min-w-60 flex-1">
        <h2 id="first-step" className="text-[17px] font-semibold leading-snug">{t('start.first_title')}</h2>
        <p className="mt-1 text-[13px] leading-5 text-text-secondary">{t(model ? 'start.first_text' : 'start.first_text_none')}</p>
        {model && <p className="mt-2 flex flex-wrap items-center gap-2"><b className="font-semibold">{model.name}</b><Pill>{formatBytes(model.size)}</Pill>{moving && <Pill tone="info">{tellDownload(progress).title}</Pill>}</p>}
      </div>
      {model && !moving ? (
        <Button variant="primary" icon={Download} loading={busy} onClick={() => void get(model.id)}>{t('models.get_size', { size: formatBytes(model.size) })}</Button>
      ) : (
        <Button variant="primary" icon={ArrowRight} onClick={openModels}>{t(moving ? 'start.see_download' : 'failure.open_models')}</Button>
      )}
    </section>
  );
}
