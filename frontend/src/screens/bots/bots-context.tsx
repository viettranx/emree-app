import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { Bot } from '../../api/localai/internal/bots';
import { t } from '../../lib/translate';
import { useAppEvent } from '../../lib/use-app-event';
import { BotsStore, BUILT_IN, type BotsState } from './bots-store';
import { BUILT_IN_FACE } from './faces';

const Context = createContext<BotsStore | null>(null);

export function BotsProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new BotsStore());
  useAppEvent('bots.changed', store.load);
  useEffect(() => void store.load(), [store]);
  return <Context value={store}>{children}</Context>;
}

export function useBotsStore(): BotsStore {
  const store = useContext(Context);
  if (!store) throw new Error('useBotsStore needs a BotsProvider');
  return store;
}

/** useBots reads one part of the state and draws again only when that part changes. */
export function useBots<T>(select: (state: BotsState) => T): T {
  const store = useBotsStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

/** Stands in until the assistants are loaded. */
const UNKNOWN = new Bot({ id: BUILT_IN, name: t('nav.bots'), avatar: BUILT_IN_FACE });

/** The assistant with this id. Like Go, one that is gone is replaced by the one of the app. */
export function useBot(id: string): Bot {
  return useBots(({ bots }) => {
    const all = bots.status === 'ready' ? bots.data : [];
    return all.find((bot) => bot.id === id) ?? all.find((bot) => bot.id === BUILT_IN) ?? UNKNOWN;
  });
}

/** With only one assistant nobody has to be told whose conversation it is. */
export const useSeveralBots = () => useBots(({ bots }) => bots.status === 'ready' && bots.data.length > 1);
