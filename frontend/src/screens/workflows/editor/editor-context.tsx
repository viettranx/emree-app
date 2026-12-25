import { createContext, useContext, useSyncExternalStore } from 'react';
import type { NodeState } from '../../../api/localai/internal/flow';
import { useWorkflows } from '../workflows-context';
import type { EditorState, EditorStore } from './editor-store';

export const EditorContext = createContext<EditorStore | null>(null);

export function useEditorStore(): EditorStore {
  const store = useContext(EditorContext);
  if (!store) throw new Error('the canvas needs an EditorContext');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useEditor<T>(select: (state: EditorState) => T): T {
  const store = useEditorStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

/** What a node did in the run that is shown. */
export function useNodeState(id: string): NodeState | undefined {
  const run = useEditor((state) => state.run);
  return useWorkflows((state) => (run ? state.views[run]?.nodes.find((one) => one.node === id) : undefined));
}
