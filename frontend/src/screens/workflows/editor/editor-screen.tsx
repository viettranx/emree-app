import { ReactFlowProvider } from '@xyflow/react';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { WorkflowService, type WorkflowView } from '../../../api/localai/internal/api';
import { LoadFailed, Loading } from '../../../components/call-state';
import { PagePanel } from '../../../layout/page-panel';
import { unwrap } from '../../../lib/call';
import { t } from '../../../lib/translate';
import { useCall } from '../../../lib/use-call';
import type { Manifests } from '../graph';
import { useNodeKinds, useWorkflows, useWorkflowsStore } from '../workflows-context';
import { must } from '../workflows-store';
import type { WorkflowsView } from '../workflows-view';
import { useAppEvent } from '../../../lib/use-app-event';
import { AssistContext } from './assist/assist-context';
import { AssistStore, type Said } from './assist/assist-store';
import { EditorContext } from './editor-context';
import { EditorPage } from './editor-page';
import { EditorStore } from './editor-store';

type Props = { id: string; /** A conversation with the assistant that goes on here. */ talk?: Said[]; tabs: ReactNode; onBack: () => void; onOpen: (view: WorkflowsView) => void };

/** The canvas of one workflow. Loaded only when somebody opens it. */
export default function EditorScreen({ id, talk, tabs, onBack, onOpen }: Props) {
  const { state, reload } = useCall(useCallback(async () => must(await unwrap(WorkflowService.Get(id, 0), null)), [id]));
  const kinds = useNodeKinds();
  const nodes = useWorkflowsStore();
  const [assist] = useState(() => new AssistStore(id, talk));
  useAppEvent('workflow.assist', assist.onAnswer);
  // Every fresh answer starts a new editor; the old one stops storing.
  const failed = state.status === 'failed' ? state.message : kinds.status === 'failed' ? kinds.message : null;
  if (failed) return <PagePanel title={t('flow.title')} onBack={onBack}><LoadFailed message={failed} onRetry={() => void Promise.all([reload(), nodes.loadNodes()])} /></PagePanel>;
  if (state.status !== 'ready' || kinds.status !== 'ready') return <PagePanel title={t('flow.title')} onBack={onBack}><Loading /></PagePanel>;
  return <Loaded key={state.data.graph?.rev} view={state.data} assist={assist} manifests={kinds.data} tabs={tabs} onBack={onBack} onOpen={onOpen} onReload={reload} />;
}

function Loaded({ view, assist, manifests, ...rest }: Omit<Props, 'id' | 'talk'> & { view: WorkflowView; assist: AssistStore; manifests: Manifests; onReload: () => Promise<void> }) {
  const [store] = useState(() => new EditorStore(view, manifests));
  const workflows = useWorkflowsStore();
  const id = store.graph.id;
  const newest = useWorkflows((state) => state.runs[id]?.[0]?.id);
  useEffect(() => store.close, [store]);
  useEffect(() => assist.attach(store), [assist, store]);
  useEffect(() => void workflows.loadRuns(id), [workflows, id]);
  // The newest run is the one on the canvas, whoever started it.
  useEffect(() => {
    store.show(newest ?? null);
    if (newest) void workflows.loadView(newest).catch(() => {});
  }, [store, workflows, newest]);
  return (
    <EditorContext value={store}>
      <AssistContext value={assist}><ReactFlowProvider><EditorPage {...rest} /></ReactFlowProvider></AssistContext>
    </EditorContext>
  );
}
