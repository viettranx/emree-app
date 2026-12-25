import { Download, Lock, ScanText } from 'lucide-react';
import { useEffect } from 'react';
import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { DownloadPanel } from './download-panel';
import { useModels, useModelsStore } from './models-context';
import { progressOf } from './models-store';

type Reader = { state: 'needed' | 'moving' | 'locked'; model: Model } | null;

/** What keeps this computer from reading the words in pictures. Null when nothing does, also where the system reads by itself, and while it is not known. */
export function usePictureReader(): Reader {
  const store = useModelsStore();
  const known = useModels(({ view }) => view.status !== 'loading');
  useEffect(() => { if (!known) void store.load(); }, [store, known]);
  const model = useModels(({ view }) => {
    const all = view.status === 'ready' ? view.data.models.filter(({ roles }) => roles.includes('ocr')) : [];
    return all.some(({ installed }) => installed) ? undefined : (all.find(({ best_for }) => best_for.includes('ocr')) ?? all[0]);
  });
  const moving = useModels((state) => !!model && progressOf(state, model) !== null);
  if (!model) return null;
  return { model, state: moving ? 'moving' : model.fit.status === Status.Locked ? 'locked' : 'needed' };
}

/** Offers the model that reads pictures right where one is needed. */
export function PictureReader({ title }: { title: string }) {
  const reader = usePictureReader();
  const store = useModelsStore();
  const progress = useModels((state) => (reader ? progressOf(state, reader.model) : null));
  const { busy, run } = useAction();
  if (!reader) return null;
  const { model, state } = reader;
  if (progress) return <DownloadPanel model={model} progress={progress} />;
  if (state === 'locked') return <Note tone="muted" icon={Lock} title={t('reader.locked')}>{model.fit.lowest?.gpu ? `${t('reader.card', { n: String(model.fit.lowest.gpu) })} ${t('reader.others')}` : t('reader.others')}</Note>;
  return (
    <Note
      tone="info"
      icon={ScanText}
      title={title}
      action={<Button size="sm" variant="primary" icon={Download} loading={busy} onClick={() => void run(() => store.download(model.id))}>{t('models.get')}</Button>}
    >
      {t('reader.text', { name: model.name, size: formatBytes(model.size) })}
    </Note>
  );
}
