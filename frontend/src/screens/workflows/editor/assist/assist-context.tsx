import { createContext, useContext, useSyncExternalStore } from 'react';
import type { AssistState, AssistStore } from './assist-store';

export const AssistContext = createContext<AssistStore | null>(null);

export function useAssistStore(): AssistStore {
  const store = useContext(AssistContext);
  if (!store) throw new Error('the assistant needs an AssistContext');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useAssist<T>(select: (state: AssistState) => T): T {
  const store = useAssistStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}
