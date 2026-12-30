import { Box, Info, Usb } from 'lucide-react';
import { useEffect } from 'react';
import type { View } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { LoadFailed } from '../../components/call-state';
import { Empty } from '../../components/empty';
import { Note } from '../../components/note';
import { PagePanel } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { ImportNote } from './import-note';
import { FasterEngine } from './faster-engine';
import { MachineCard } from './machine-card';
import { useModels, useModelsStore } from './models-context';
import { RoleGroup } from './role-group';

export function ModelsScreen() {
  const store = useModelsStore();
  const view = useModels((state) => state.view);
  const importing = useModels((state) => state.importing);
  useEffect(() => void store.load(), [store]);
  return (
    <PagePanel
      title={t('nav.models')}
      actions={<Button size="sm" icon={Usb} disabled={importing} onClick={() => void store.importFolder()}>{t('models.import')}</Button>}
    >
      <ImportNote />
      {view.status === 'loading' && <ModelsLoading />}
      {view.status === 'failed' && <LoadFailed message={view.message} onRetry={() => void store.load()} />}
      {view.status === 'ready' && <Content view={view.data} />}
    </PagePanel>
  );
}

function Content({ view: { machine, engine_ready, models } }: { view: View }) {
  return (
    <>
      {!engine_ready && <Note tone="muted" icon={Info} title={t('models.no_engine_title')}>{t('models.no_engine_text')}</Note>}
      <MachineCard machine={machine} />
      <FasterEngine />
      {models.length === 0 && <Empty icon={Box} title={t('models.empty_title')} text={t('models.empty_text')} />}
      <RoleGroup models={models} role="chat" />
      <RoleGroup models={models} role="translate" />
      <RoleGroup models={models} role="speech" />
      <RoleGroup models={models} role="ocr" />
    </>
  );
}

const BONE = 'animate-pulse rounded-[var(--radius-panel)] bg-text-muted/20';

function ModelsLoading() {
  return (
    <div role="status" aria-label={t('common.loading')} className="flex flex-col gap-4">
      <div className={`${BONE} h-56`} />
      <div className={`${BONE} h-5 w-40`} />
      <div className={`${BONE} h-36`} />
      <div className="grid grid-cols-2 gap-3">
        <div className={`${BONE} h-32`} />
        <div className={`${BONE} h-32`} />
      </div>
    </div>
  );
}
