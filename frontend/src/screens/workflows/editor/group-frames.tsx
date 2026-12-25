import { ViewportPortal, type Node } from '@xyflow/react';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { groupOf } from '../looks';
import { useEditor, useEditorStore } from './editor-context';
import { shownDrawing, shownGraph } from './editor-store';
import { NODE_WIDTH } from './step-node';

const PAD = 18;
const HEAD = 34;

/** Frames behind the nodes that belong together. A press on the name chooses all of them. */
export function GroupFrames({ nodes }: { nodes: Node[] }) {
  const store = useEditorStore();
  const groups = useEditor((state) => shownGraph(state).groups);
  const cards = useEditor((state) => shownDrawing(state).cards);
  if (!groups?.length) return null;
  const places = new Map(nodes.map((node) => [node.id, node]));
  return (
    <ViewportPortal>
      {groups.map((group, i) => {
        const inside = group.nodes.flatMap((id) => places.get(id) ?? []);
        if (inside.length === 0) return null;
        const left = Math.min(...inside.map((node) => node.position.x)) - PAD;
        const top = Math.min(...inside.map((node) => node.position.y)) - HEAD;
        const right = Math.max(...inside.map((node) => node.position.x + (node.measured?.width ?? NODE_WIDTH))) + PAD;
        const bottom = Math.max(...inside.map((node) => node.position.y + (node.measured?.height ?? 110))) + PAD;
        const colour = groupOf(cards[inside[0]?.id ?? '']?.group).fill;
        const name = group.title || t('flow.group');
        return (
          <div key={i} className="pointer-events-none absolute left-0 top-0 rounded-2xl border" style={{ transform: `translate(${left}px, ${top}px)`, width: right - left, height: bottom - top, zIndex: -1, borderColor: `color-mix(in oklab, ${colour} 45%, transparent)`, background: `color-mix(in oklab, ${colour} 9%, transparent)` }}>
            <button type="button" onClick={() => store.select(group.nodes)} title={name} className={cn('nopan pointer-events-auto ml-2 mt-1.5 block max-w-[calc(100%-16px)] cursor-pointer truncate rounded-md px-1.5 text-left text-[13px] font-semibold leading-5 text-text-secondary hover:text-text-primary', FOCUS)}>{name}</button>
          </div>
        );
      })}
    </ViewportPortal>
  );
}
