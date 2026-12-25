import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { WorkflowsStore, type WorkflowsState } from './workflows-store';

const Context = createContext<WorkflowsStore | null>(null);

export function WorkflowsProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new WorkflowsStore());
  useAppEvent('workflow.run', store.onRun);
  useAppEvent('workflow.node', store.onNode);
  useAppEvent('workflow.asking', store.onAsking);
  useAppEvent('fashion.changed', store.loadPictures);
  useEffect(() => {
    void store.loadPictures();
    void store.load();
    void store.loadQuestions();
  }, [store]);
  return <Context value={store}>{children}</Context>;
}

export function useWorkflowsStore(): WorkflowsStore {
  const store = useContext(Context);
  if (!store) throw new Error('workflows need a WorkflowsProvider');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useWorkflows<T>(select: (state: WorkflowsState) => T): T {
  const store = useWorkflowsStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

/** The kinds of nodes this version has, loaded when a page first needs them. */
export function useNodeKinds() {
  const store = useWorkflowsStore();
  useEffect(() => void store.loadNodes(), [store]);
  return useWorkflows((state) => state.nodes);
}
