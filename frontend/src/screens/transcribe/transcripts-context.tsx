import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { TranscriptsStore, type TranscriptsState } from './transcripts-store';

const Context = createContext<TranscriptsStore | null>(null);

export function TranscriptsProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new TranscriptsStore());
  useAppEvent('transcript.progress', store.onProgress);
  useAppEvent('transcript.changed', store.onChanged);
  useEffect(() => void store.load(), [store]);
  return <Context value={store}>{children}</Context>;
}

export function useTranscriptsStore(): TranscriptsStore {
  const store = useContext(Context);
  if (!store) throw new Error('recordings need a TranscriptsProvider');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useTranscripts<T>(select: (state: TranscriptsState) => T): T {
  const store = useTranscriptsStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}
