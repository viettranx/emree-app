import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { FashionStore, type FashionState } from './fashion-store';

const Context = createContext<FashionStore | null>(null);

export function FashionProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new FashionStore());
  useAppEvent('fashion.step', store.onStep);
  useAppEvent('fashion.changed', store.onChanged);
  useEffect(() => void store.load(), [store]);
  return <Context value={store}>{children}</Context>;
}

export function useFashionStore(): FashionStore {
  const store = useContext(Context);
  if (!store) throw new Error('outfits need a FashionProvider');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useFashion<T>(select: (state: FashionState) => T): T {
  const store = useFashionStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}
