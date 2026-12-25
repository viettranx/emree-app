import { createContext, useContext, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { KnowledgeStore, type KnowledgeState } from './knowledge-store';

const Context = createContext<KnowledgeStore | null>(null);

export function KnowledgeProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new KnowledgeStore());
  useAppEvent('knowledge.adding', store.onAdding);
  useAppEvent('knowledge.changed', store.onChanged);
  return <Context value={store}>{children}</Context>;
}

export function useKnowledgeStore(): KnowledgeStore {
  const store = useContext(Context);
  if (!store) throw new Error('knowledge sets need a KnowledgeProvider');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useKnowledge<T>(select: (state: KnowledgeState) => T): T {
  const store = useKnowledgeStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}
