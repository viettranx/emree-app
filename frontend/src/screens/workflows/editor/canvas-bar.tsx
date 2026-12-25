import { MiniMap, useNodesStore, useReactFlow, useViewportStore } from '@xyflow/react';
import { LayoutGrid, Maximize, Minus, Plus, SquarePlus, StickyNote } from 'lucide-react';
import { IconButton } from '../../../components/icon-button';
import { t } from '../../../lib/translate';
import { useMediaQuery } from '../../../lib/use-media-query';
import { groupOf } from '../looks';
import { arranged } from './arrange';
import { addNote, moveNodes } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { isFixed, shownDrawing } from './editor-store';
import { noteId } from './canvas-nodes';
import { isCalm } from './see-node';

const BAR = 'absolute bottom-3 z-10 flex items-center rounded-xl border border-border bg-surface-popover p-1 shadow-[var(--shadow-1)]';

/** How the canvas is looked at, and the few things that belong to no single node. */
export function CanvasBar({ onAdd, narrow }: { onAdd: () => void; /** The assistant needs the room. */ narrow: boolean }) {
  const store = useEditorStore();
  const flow = useReactFlow();
  const percent = useViewportStore((state) => Math.round(state.transform[2] * 100));
  const measured = useNodesStore((state) => state.nodes.length > 0);
  const cards = useEditor((state) => shownDrawing(state).cards);
  const fixed = useEditor(isFixed);
  const palette = useMediaQuery('(min-width: 1180px)');
  const see = (duration = 250) => void flow.fitView({ padding: '6%', maxZoom: 1, duration: isCalm() ? 0 : duration });
  const tidy = () => {
    store.edit((graph) => moveNodes(graph, arranged(graph, (id) => flow.getNode(id)?.measured?.height)));
    requestAnimationFrame(() => see());
  };
  const note = () => {
    const at = flow.screenToFlowPosition({ x: innerWidth / 2, y: innerHeight / 3 });
    store.edit((graph) => addNote(graph, { text: '', pos: [Math.round(at.x), Math.round(at.y)] }));
    store.select([noteId((store.graph.notes?.length ?? 1) - 1)]);
  };
  return (
    <>
      <div className={`${BAR} left-3`} role="toolbar" aria-label={t('flow.canvas_tools')}>
        {!fixed && (!palette || narrow) && <IconButton size="sm" icon={SquarePlus} label={t('flow.add_node')} onClick={onAdd} />}
        <IconButton size="sm" icon={Minus} label={t('flow.zoom_out')} onClick={() => void flow.zoomOut()} />
        <button type="button" onClick={() => void flow.zoomTo(1)} data-tip={t('flow.zoom_whole')} className="h-8 w-12 cursor-pointer rounded-lg text-center text-[12.5px] tabular-nums text-text-secondary hover:bg-surface-tertiary">{percent}%</button>
        <IconButton size="sm" icon={Plus} label={t('flow.zoom_in')} onClick={() => void flow.zoomIn()} />
        <IconButton size="sm" icon={Maximize} label={t('flow.see_whole')} onClick={() => see()} />
        {!fixed && <IconButton size="sm" icon={LayoutGrid} label={t('flow.tidy')} onClick={tidy} />}
        {!fixed && <IconButton size="sm" icon={StickyNote} label={t('flow.add_note')} onClick={note} />}
      </div>
      {measured && palette && !narrow && (
        <MiniMap
          pannable
          zoomable
          width={148}
          height={92}
          position="bottom-right"
          nodeColor={({ id }) => groupOf(cards[id]?.group).fill}
          nodeBorderRadius={16}
          bgColor="var(--color-surface-popover)"
          maskColor="color-mix(in oklab, var(--color-text-muted) 14%, transparent)"
          className="!m-3 overflow-hidden rounded-xl border border-border shadow-[var(--shadow-1)]"
        />
      )}
    </>
  );
}
