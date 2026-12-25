import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { PicturesStore, type PicturesState } from './pictures-store';

const Context = createContext<PicturesStore | null>(null);

export function PicturesProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new PicturesStore());
  useAppEvent('fashion.changed', store.onChanged); // one engine makes all pictures
  useEffect(() => void store.load(), [store]);
  return <Context value={store}>{children}</Context>;
}

export function usePicturesStore(): PicturesStore {
  const store = useContext(Context);
  if (!store) throw new Error('pictures need a PicturesProvider');
  return store;
}

/** The whole state, because its parts belong together on a page. */
export function usePictures(): PicturesState {
  const store = usePicturesStore();
  return useSyncExternalStore(store.subscribe, () => store.state);
}
