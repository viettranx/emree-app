import { BaseEdge, EdgeLabelRenderer, getBezierPath, getSmoothStepPath, type EdgeProps } from '@xyflow/react';
import { X } from 'lucide-react';
import { memo } from 'react';
import { IconButton } from '../../../components/icon-button';
import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { colourOf } from '../looks';
import { removeWires } from './edit-graph';
import { useEditor, useEditorStore, useNodeState } from './editor-context';
import { isFixed, shownDrawing } from './editor-store';

/** A wire in the colour of what goes through it; a thick one carries a list. memo: as for the nodes. */
export const WireEdge = memo(function WireEdge({ id, target, selected, sourceX, sourceY, targetX, targetY, sourcePosition, targetPosition }: EdgeProps) {
  const store = useEditorStore();
  const fixed = useEditor(isFixed);
  const mark = useEditor((state) => state.preview?.wires[id]);
  const wire = useEditor((state) => shownDrawing(state).wires.find((one) => one.id === id));
  const running = useNodeState(target)?.state === 'running';
  if (!wire) return null;
  const ends = { sourceX, sourceY, targetX, targetY, sourcePosition, targetPosition };
  // A wire that goes back runs round the nodes instead of through them.
  const [path, x, y] = targetX < sourceX + 16 ? getSmoothStepPath({ ...ends, borderRadius: 14, offset: 22 }) : getBezierPath(ends);
  return (
    <>
      <BaseEdge path={path} interactionWidth={18} className={cn('wire', running && 'wire-runs', mark && 'wire-draft', mark === 'remove' && 'opacity-40')} style={{ stroke: selected ? 'var(--color-accent)' : wire.kind ? colourOf(wire.kind) : 'var(--color-text-muted)', strokeWidth: (wire.list ? 4 : 2) + (selected ? 1 : 0) }} />
      {selected && !fixed && (
        <EdgeLabelRenderer>
          <IconButton size="sm" icon={X} label={t('flow.wire_remove')} onClick={() => store.edit((graph) => removeWires(graph, new Set([id])))} className="nopan pointer-events-auto absolute left-0 top-0 !size-7 !rounded-full border border-border bg-surface-popover shadow-[var(--shadow-1)]" style={{ transform: `translate(-50%, -50%) translate(${x}px, ${y}px)` }} />
        </EdgeLabelRenderer>
      )}
    </>
  );
});
