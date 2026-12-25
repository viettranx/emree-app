import { useEffect, useState } from 'react';
import type { Drawing } from '../../api/localai/internal/fashion';
import { Loading, LoadFailed } from '../../components/call-state';
import { t } from '../../lib/translate';
import { Panel } from '../fashion/panel';
import { EditPage } from './edit-page';
import { MakePage } from './make-page';
import { usePictures, usePicturesStore } from './pictures-context';
import type { Work } from './pictures-store';
import { WordsPage } from './words-page';

/** Pictures from words, and changes to photos. */
export function PicturesScreen({ work, onWork, onBack }: { work: Work; onWork: (work: Work) => void; onBack: () => void }) {
  const store = usePicturesStore();
  const { view } = usePictures();
  const [wording, setWording] = useState<Drawing | null>(null);
  const title = t(work === 'make' ? 'job.make_image' : 'job.edit_image');
  useEffect(() => {
    void store.load();
    return store.forget;
  }, [store]);
  if (view.status !== 'ready') return <Panel title={title} subtitle={t('picture.subtitle')} onBack={onBack}>{view.status === 'failed' ? <LoadFailed message={view.message} onRetry={() => void store.load()} /> : <Loading />}</Panel>;
  if (wording) return <WordsPage drawing={wording} title={title} onBack={() => setWording(null)} />;
  if (work === 'make') return <MakePage view={view.data} onBack={onBack} onWords={setWording} onEdit={() => onWork('edit')} />;
  return <EditPage view={view.data} onBack={onBack} onWords={setWording} onMake={() => onWork('make')} />;
}
