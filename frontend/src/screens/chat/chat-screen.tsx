import { ArrowDown, Hand } from 'lucide-react';
import { useCallback, useEffect, useRef } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { State } from '../../api/localai/internal/workflows/chat';
import { LoadFailed } from '../../components/call-state';
import { useToast } from '../../components/toast';
import { PANEL } from '../../layout/page-panel';
import { CallError, messageOf } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { BotAvatar } from '../bots/bot-avatar';
import { useBots, useSeveralBots } from '../bots/bots-context';
import { useChatBlock } from '../models/chat-ready';
import { useChat, useChatStore } from './chat-context';
import { waitingSession } from './waiting-session';
import { ChatEmpty } from './chat-empty';
import { ChatLocked } from './chat-locked';
import { Composer, type ComposerHandle, type SendAnswer } from './composer';
import { toMessage, type Draft } from './draft';
import { ChatStatus } from './chat-status';
import { EngineNotice } from './engine-notice';
import { Thread } from './thread';
import { useAnswerStep } from './use-answer-step';
import { useChatBot, useWebIn } from './use-web';
import { useStickToBottom } from './use-stick-to-bottom';

type Props = { session: string | null; think: boolean; onThink: (think: boolean) => void; onOpened: (session: string) => void; onEditBot: (bot: Bot) => void };

/** One conversation, or a new one while session is null. Mounted anew for each conversation. */
export function ChatScreen({ session, think, onThink, onOpened, onEditBot }: Props) {
  const store = useChatStore();
  const toast = useToast();
  const draftKey = session ?? '';
  const block = useChatBlock();
  const field = useRef<ComposerHandle>(null);
  const conversation = useChat((state) => (session ? state.conversations[session] : undefined));
  const known = useChat((state) => (session && state.sessions.status === 'ready' ? state.sessions.data.find(({ id }) => id === session) : undefined));
  const title = known?.title;
  const chosen = useBots((state) => state.chosen);
  const bot = useChatBot(draftKey);
  const web = useWebIn(draftKey, bot);
  const listed = useBots((state) => state.bots.status === 'ready');
  const several = useSeveralBots();
  const { box, content, away, toBottom } = useStickToBottom();
  const waits = useChat((state) => session !== null && waitingSession(state) === session);
  const answerStep = useAnswerStep();
  const writing = conversation?.status === 'ready' && conversation.data.at(-1)?.state === State.Writing;

  useEffect(() => {
    field.current?.focus();
    if (!session) return;
    void store.load(session);
    void store.web.load(session);
  }, [store, session]);

  const send = async (draft: Draft): Promise<SendAnswer> => {
    const { text, tokens } = toMessage(draft);
    try {
      const opened = await store.send(draftKey, listed ? bot.id : chosen, text, think, web?.on ?? false, tokens);
      toBottom(false);
      if (!session) onOpened(opened);
      return 'sent';
    } catch (error) {
      toast(messageOf(error), 'err');
      return error instanceof CallError && error.code === 'file_gone' ? 'file_gone' : 'refused';
    }
  };

  const stop = () => {
    field.current?.focus(); // the button goes away with the answer
    if (session) store.stop(session).catch((error: unknown) => toast(messageOf(error), 'err'));
  };

  // Stable: it reaches every answer, and a new one would draw the last of them again.
  const begin = useCallback((start: (session: string) => Promise<void>) => {
    field.current?.focus();
    toBottom(false);
    if (session) start(session).catch((error: unknown) => toast(messageOf(error), 'err'));
  }, [session, toast, toBottom]);
  const retry = useCallback(() => begin((id) => store.retry(id, think)), [begin, store, think]);
  const goOn = useCallback(() => begin(store.goOn), [begin, store]);
  const allow = useCallback<typeof answerStep>((...answer) => {
    field.current?.focus({ preventScroll: true }); // the pressed button goes away
    return answerStep(...answer);
  }, [answerStep]);

  return (
    <main className={`${PANEL} relative flex-1`}>
      <header className="window-drag flex h-14 shrink-0 items-center gap-2 border-b border-border px-4">
        {several && (
          <button type="button" onClick={() => onEditBot(bot)} aria-label={t('chat.bot_edit', { name: bot.name })} data-tip={t('chat.bot_edit', { name: bot.name })} className={cn('shrink-0 cursor-pointer rounded-lg transition-opacity hover:opacity-85', FOCUS)}>
            <BotAvatar face={bot.avatar} size="sm" />
          </button>
        )}
        <h1 className="min-w-0 flex-1 truncate text-heading" title={title}>{title ?? t('chat.new_title')}</h1>
        <EngineNotice />
        <ChatStatus messages={conversation?.status === 'ready' ? conversation.data : undefined} wanted={bot.model} />
      </header>
      <div className="canvas-dots relative flex min-h-0 flex-1 flex-col">
        <div className="relative flex min-h-0 flex-1 flex-col">
          {/* relative: the hidden labels in the messages are placed absolutely and must scroll with them */}
          <div ref={box} className="relative min-h-0 flex-1 overflow-y-auto px-4">
            <div ref={content} className="mx-auto flex min-h-full max-w-[660px] flex-col py-[22px]">
              {!session && <ChatEmpty bot={bot} web={web !== null} onIdea={block ? undefined : (idea) => field.current?.write(idea)} />}
              {session && (!conversation || conversation.status === 'loading') && <ChatLoading />}
              {conversation?.status === 'failed' && <LoadFailed message={conversation.message} onRetry={() => session && void store.load(session)} />}
              {session && conversation?.status === 'ready' && <Thread session={session} bot={bot} messages={conversation.data} onRetry={retry} onContinue={goOn} onAllow={allow} />}
            </div>
          </div>
          {away && (
            <button
              type="button"
              onClick={() => { toBottom(true); field.current?.focus({ preventScroll: true }); }}
              className={cn('absolute bottom-3 left-1/2 z-10 inline-flex -translate-x-1/2 cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-full border bg-surface-popover px-3.5 py-2 text-[12.5px] font-semibold shadow-[var(--shadow-2)] hover:bg-surface-tertiary', waits ? 'border-warning/60 text-warning-text' : 'border-border text-text-secondary', FOCUS)}
            >
              {waits ? <Hand className="size-3.5" aria-hidden /> : <ArrowDown className="size-3.5" aria-hidden />}
              {t(waits ? 'step.ask_waits' : 'chat.to_newest')}
            </button>
          )}
        </div>
        {/* An answer that is being written can still be stopped. */}
        {block && !writing ? <ChatLocked why={block} /> : <Composer ref={field} session={draftKey} bot={bot} think={think} onThink={onThink} writing={writing} onSend={send} onStop={stop} />}
      </div>
    </main>
  );
}

const BONE = 'animate-pulse rounded-lg bg-text-muted/20';

function ChatLoading() {
  return (
    <div role="status" aria-label={t('common.loading')} className="flex flex-col gap-4">
      <div className={`${BONE} h-12 w-64 self-end`} />
      <div className="flex gap-3">
        <div className={`${BONE} size-[26px]`} />
        <div className="flex flex-1 flex-col gap-2">
          <div className={`${BONE} h-4 w-3/4`} />
          <div className={`${BONE} h-4 w-full`} />
          <div className={`${BONE} h-4 w-1/2`} />
        </div>
      </div>
    </div>
  );
}
