import { createContext, useContext, useState, useSyncExternalStore, type ReactNode } from 'react';
import { State } from '../../api/localai/internal/downloads';
import { useAppEvent } from '../../lib/use-app-event';
import { percentOf } from './download-text';
import { ModelsStore, progressOf, type ModelsState } from './models-store';

const Context = createContext<ModelsStore | null>(null);

export function ModelsProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new ModelsStore());
  useAppEvent('download.progress', store.onProgress);
  useAppEvent('models.changed', store.load);
  return <Context value={store}>{children}</Context>;
}

export function useModelsStore(): ModelsStore {
  const store = useContext(Context);
  if (!store) throw new Error('useModelsStore needs a ModelsProvider');
  return store;
}

/** useModels reads one part of the state and draws again only when that part changes. */
export function useModels<T>(select: (state: ModelsState) => T): T {
  const store = useModelsStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

/** How far the download that uses the network right now has come: in percent, -1 while unknown, null when there is none. */
export function useRunningDownload(): number | null {
  return useModels((state) => {
    // Before the page was opened there are only the events; after that a download may be known from the view alone.
    const viewed = state.view.status === 'ready' ? state.view.data.models.map((model) => progressOf(state, model)) : [];
    const known = [...viewed, ...Object.values(state.progress)];
    const running = known.find((progress) => progress?.state === State.Running);
    return running ? (percentOf(running) ?? -1) : null;
  });
}
