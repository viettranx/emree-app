import { useReactFlow } from '@xyflow/react';
import { useEditorStore } from './editor-context';
import { shownGraph } from './editor-store';

export const isCalm = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

/** Chooses a node and moves the canvas to it. Nothing happens for one that is not there any more. */
export function useSeeNode() {
  const store = useEditorStore();
  const flow = useReactFlow();
  return (id: string) => {
    const node = shownGraph(store.state).nodes.find((one) => one.id === id);
    if (!node) return;
    store.select([id]);
    void flow.setCenter(node.pos[0] + 114, node.pos[1] + 60, { zoom: Math.max(flow.getZoom(), 0.8), duration: isCalm() ? 0 : 250 });
  };
}
