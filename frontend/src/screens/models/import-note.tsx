import { CircleCheck, FolderInput, TriangleAlert } from 'lucide-react';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { useModels, useModelsStore } from './models-context';

/** An import takes minutes, so it is told here and not in a toast that is gone by then. */
export function ImportNote() {
  const store = useModelsStore();
  const importing = useModels((state) => state.importing);
  const result = useModels((state) => state.imported);
  if (importing) {
    return (
      <div role="status" className="run-ring flex items-start gap-3 rounded-xl border border-transparent px-3.5 py-3 text-[13px] leading-5">
        <FolderInput className="twinkle mt-0.5 size-4 shrink-0 text-accent" aria-hidden />
        <div className="min-w-0 flex-1">
          <b className="animate-text-shimmer font-semibold">{t('models.importing_title')}</b>
          <p className="text-text-secondary">{t('models.importing_text')}</p>
        </div>
      </div>
    );
  }
  if (!result) return null;
  const hide = <Button size="sm" onClick={store.hideImported}>{t('models.hide')}</Button>;
  if (!result.ok) return <Note tone="err" icon={TriangleAlert} title={t('models.import_failed')} action={hide}>{result.message}</Note>;
  return (
    <Note tone="ok" icon={CircleCheck} title={t('models.imported_title', { names: result.names.join(', ') })} action={hide}>
      {result.unknown > 0 ? t('models.imported_unknown', { n: String(result.unknown) }) : t('models.imported_all')}
    </Note>
  );
}
