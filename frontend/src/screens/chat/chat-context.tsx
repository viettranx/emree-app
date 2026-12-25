import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import { ChatStore, type ChatState } from './chat-store';

const Context = createContext<ChatStore | null>(null);

export function ChatProvider({ children }: { children: ReactNode }) {
  const [store] = useState(() => new ChatStore());
  useAppEvent('chat.delta', store.onDelta);
  useAppEvent('chat.step', store.onStep);
  useAppEvent('chat.changed', store.onChanged);
  useAppEvent('chat.web', store.web.onWeb);
  useAppEvent('engine.state', store.onEngine);
  useAppEvent('bots.changed', store.loadSessions); // a deleted assistant hands its conversations over
  useEffect(() => void store.loadSessions(), [store]);
  return <Context value={store}>{children}</Context>;
}

export function useChatStore(): ChatStore {
  const store = useContext(Context);
  if (!store) throw new Error('useChatStore needs a ChatProvider');
  return store;
}

/** useChat reads one part of the state and draws again only when that part changes. */
export function useChat<T>(select: (state: ChatState) => T): T {
  const store = useChatStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}
