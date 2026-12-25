import { useSyncExternalStore } from 'react';
import { Access, type Bot } from '../../api/localai/internal/bots';
import { useSetting } from '../../lib/settings-context';
import { useBot, useBots } from '../bots/bots-context';
import { useChat, useChatStore } from './chat-context';
import type { WebHere } from './web-store';

/** The web in one conversation ('' is the new one). null: this assistant cannot use it, or nobody may. */
export function useWebIn(session: string, bot: Bot): (WebHere & { known: boolean }) | null {
  const { web } = useChatStore();
  const here = useSyncExternalStore(web.subscribe, () => web.state.chats[session]);
  const enabled = useSetting('web.enabled') === true;
  const inNew = useSetting('web.on_in_new_chats') === true;
  if (!enabled || (bot.access !== Access.Read && bot.access !== Access.Write)) return null;
  return here ? { ...here, known: true } : { on: !session && inNew, sites: [], known: !session };
}

/** Who a conversation is with. It stays with its assistant; only a new one can choose. */
export function useChatBot(session: string): Bot {
  const own = useChat((state) => (session && state.sessions.status === 'ready' ? state.sessions.data.find(({ id }) => id === session)?.bot : undefined));
  const chosen = useBots((state) => state.chosen);
  return useBot(session ? (own ?? '') : chosen);
}
