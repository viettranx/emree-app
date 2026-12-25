import { useReactFlow } from '@xyflow/react';
import { Lock } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';
import { Button } from '../../../components/button';
import { useConfirm } from '../../../components/confirm-dialog';
import { PANEL } from '../../../layout/page-panel';
import { useGuard } from '../../../lib/leave-guard';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { useMediaQuery } from '../../../lib/use-media-query';
import { useWorkflowsStore } from '../workflows-context';
import type { WorkflowsView } from '../workflows-view';
import { useAssist, useAssistStore } from './assist/assist-context';
import { AssistPanel } from './assist/assist-panel';
import { Canvas } from './canvas';
import { indexOfNote } from './canvas-nodes';
import { addNode } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { EditorHeader } from './editor-header';
import { NodePanel } from './node-panel';
import { NodeSearch } from './node-search';
import { RunDialog } from './run-dialog';
import { SelectionPanel } from './selection-panel';
import { StatusStrip } from './status-strip';
import { NODE_WIDTH } from './step-node';
import { useEditorKeys } from './use-editor-keys';

type Props = { tabs: ReactNode; onBack: () => void; onOpen: (view: WorkflowsView) => void; onReload: () => Promise<void> };

export function EditorPage({ tabs, onBack, onOpen, onReload }: Props) {
  const store = useEditorStore();
  const workflows = useWorkflowsStore();
  const confirm = useConfirm();
  const flow = useReactFlow();
  const { busy, run } = useAction();
  const palette = useMediaQuery('(min-width: 1180px)');
  const [running, setRunning] = useState<{ until?: string } | null>(null);
  const readOnly = useEditor((state) => state.readOnly);
  const chosen = useEditor((state) => state.nodes);
  const saving = useEditor((state) => state.saving);
  const locked = useEditor((state) => state.locked);
  const assist = useAssistStore();
  const assisting = useAssist((state) => state.open);
  const toggle = useRef<HTMLButtonElement>(null);
  const nodes = chosen.filter((id) => indexOfNote(id) < 0);
  const [first] = nodes;
  useEditorKeys();

  const settle = async (): Promise<boolean> => {
    if (await store.flush()) return true;
    if (store.state.saving !== 'conflict') return (await confirm({ title: t('flow.unsaved_title'), text: store.state.refused, confirmLabel: t('leave.drop'), cancelLabel: t('leave.stay'), danger: true })) !== null;
    return resolve();
  };
  /** Another window or an update stored a newer version: that one, or both. */
  const resolve = async (): Promise<boolean> => {
    const { graph } = store;
    const answer = await confirm({ title: t('flow.conflict_title'), text: t('flow.conflict_text'), confirmLabel: t('flow.conflict_copy'), extraLabel: t('flow.conflict_newest'), cancelLabel: t('leave.stay') });
    if (!answer) return false;
    if (answer.extra) {
      store.close();
      await onReload();
      return true;
    }
    return run(async () => {
      const id = await workflows.saveAs(graph, t('flow.copy_name', { name: graph.name }));
      store.close();
      onOpen({ name: 'edit', id });
    }, t('flow.copied'));
  };
  useGuard(saving !== 'saved', settle);

  const copy = () => void run(async () => onOpen({ name: 'edit', id: await workflows.copy(store.graph.id, t('flow.copy_name', { name: store.graph.name })) }), t('flow.copied_edit'));
  const start = (until?: string) => void store.flush().then((stored) => (stored ? setRunning({ until }) : void settle()));
  const add = (type: string) => {
    const manifest = store.manifests[type];
    // Beside the chosen node, or in the middle of what can be seen.
    const beside = store.graph.nodes.find(({ id }) => id === first);
    const middle = flow.screenToFlowPosition({ x: innerWidth / 2, y: innerHeight / 2 });
    const spot: [number, number] = beside ? [beside.pos[0] + NODE_WIDTH + 72, beside.pos[1]] : [Math.round(middle.x - NODE_WIDTH / 2), Math.round(middle.y - 40)];
    while (store.graph.nodes.some(({ pos }) => Math.abs(pos[0] - spot[0]) < 40 && Math.abs(pos[1] - spot[1]) < 40)) spot[1] += 60;
    const added = manifest && addNode(store.graph, manifest, spot);
    if (!added) return;
    store.edit(() => added.graph);
    store.select([added.id]);
  };
  return (
    <main className={`${PANEL} relative flex-1`}>
      <EditorHeader toggle={toggle} tabs={tabs} onBack={onBack} onRun={() => start()} onResolve={() => void settle()} onOpen={onOpen} />
      {readOnly && (
        <div className="flex shrink-0 items-center gap-3 border-b border-border bg-info/10 px-4 py-2 text-[13px]">
          <Lock className="size-4 shrink-0 text-info" aria-hidden />
          <span className="min-w-0 flex-1">{t('flow.read_only')}</span>
          <Button size="sm" variant="primary" loading={busy} onClick={copy}>{t('flow.copy_to_edit')}</Button>
        </div>
      )}
      <div className="flex min-h-0 flex-1">
        {palette && !readOnly && !assisting && !locked && <aside aria-label={t('flow.all_nodes')} className="flex w-[208px] shrink-0 flex-col border-r border-border"><NodeSearch manifests={store.manifests} label={t('flow.find_node')} draggable onPick={({ type }) => add(type)} /></aside>}
        <div className="relative flex min-w-0 flex-1">
          <Canvas />
          <StatusStrip />
        </div>
        {assisting && <AssistPanel onOpen={onOpen} onClose={() => { assist.setOpen(false); toggle.current?.focus(); }} />}
        {!assisting && !locked && nodes.length === 1 && first && <NodePanel id={first} onRun={start} />}
        {!assisting && !locked && nodes.length > 1 && <SelectionPanel ids={nodes} />}
      </div>
      {running && <RunDialog until={running.until} onClose={() => setRunning(null)} />}
    </main>
  );
}
