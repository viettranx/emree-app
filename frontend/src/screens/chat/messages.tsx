import { ArrowDown, ArrowUp, Copy, GlobeOff, RefreshCw } from 'lucide-react';
import { memo } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import type { Source } from '../../api/localai/internal/agent';
import { ChatService } from '../../api/localai/internal/api';
import { State, type Message } from '../../api/localai/internal/workflows/chat';
import { IconButton } from '../../components/icon-button';
import { useCopyText } from '../../lib/copy-text';
import { unwrap } from '../../lib/call';
import { formatTime } from '../../lib/format';
import { tellNumber } from '../../lib/read-number';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { AllowWeb } from './allow-web';
import { AnswerOutcome } from './answer-outcome';
import { KeptNotice, NotSavedNotice } from './answer-notices';
import { BotAvatar } from '../bots/bot-avatar';
import { AnswerBody, PersonBubble } from './bubbles';
import { useChat } from './chat-context';
import { answerKey } from './chat-store';
import { fromMessage } from './draft';
import { SentFile } from './file-pill';
import { plainMath } from './plain-math';
import { SaveAnswer } from './save-answer';
import { SentPictures } from './sent-pictures';
import type { useAnswerStep } from './use-answer-step';

export const PersonMessage = memo(({ session, message }: { session: string; message: Message }) => (
  <div className="mb-[18px] flex flex-col items-end gap-1.5">
    <SentPictures session={session} message={message} />
    <PersonBubble>
      {fromMessage(message.text, message.files ?? []).map((part, i) => (typeof part === 'string' ? part : <SentFile key={i} file={part} />))}
      {/* Beside the last words when there is room, so a short message stays one line high. */}
      <time data-small className="float-right -mb-1 ml-3 mt-2.5 text-[11px] leading-4 text-text-secondary">{formatTime(message.created_at)}</time>
    </PersonBubble>
  </div>
));

/** What the engine measured for an answer. What is unknown, as for a stopped answer, is left out. */
function Counts({ message: { tokens_per_s, tokens_in, tokens_out } }: { message: Message }) {
  const tokens = [['tokens_in', tokens_in, ArrowUp], ['tokens_out', tokens_out, ArrowDown]] as const;
  return (
    <span className="ml-1.5 inline-flex items-center gap-1.5 whitespace-nowrap tabular-nums">
      {tokens_per_s > 0 && <span data-tip={t('chat.speed_tip', { n: tellNumber(tokens_per_s, 1) })}>{t('chat.speed', { n: tellNumber(tokens_per_s, 1) })}</span>}
      {tokens.map(([key, n, Icon]) => n > 0 && (
        <span key={key} data-tip={t(`chat.${key}_tip`, { n: tellNumber(n, 0) })} className="inline-flex items-center gap-px">
          <Icon className="size-3 shrink-0" aria-hidden />
          <span className="sr-only">{t(`chat.${key}`)} </span>
          {tellNumber(n, 0)}
        </span>
      ))}
    </span>
  );
}

type AnswerProps = {
  session: string;
  message: Message;
  /** Who the conversation is with. */
  bot: Bot;
  /** The question came with files. */
  withFiles: boolean;
  onRetry?: () => void;
  /** Writes on where the answer ended too early. */
  onContinue?: () => void;
  onAllow: ReturnType<typeof useAnswerStep>;
};

/** Listens to the running text itself, so that a new piece draws only this one message again. */
export const Answer = memo(({ session, message, bot, withFiles, onRetry, onContinue, onAllow }: AnswerProps) => {
  const copy = useCopyText();
  const { run } = useAction();
  const writing = message.state === State.Writing;
  const live = useChat((state) => (writing && state.live[session]?.seq === message.seq ? state.live[session] : undefined));
  const known = useChat((state) => state.seconds[answerKey(session, message.seq)]);
  const text = live?.text ?? message.text;
  const unsaved = message.code === 'not_saved' && !writing && text !== '';
  const done = message.state === State.Done;
  // The words between the steps belong to the answer too.
  const words = [...message.steps.map((step) => step.text), text].filter(Boolean).join('\n\n');
  const openSource = ({ n, host }: Source) => void run(async () => void (await unwrap(ChatService.OpenSource(session, message.seq, n), false)), t('web.opening', { host }));
  return (
    <div className="mb-[18px] flex min-w-0 items-start gap-3">
      <BotAvatar face={bot.avatar} size="sm" />
      <AnswerBody name={bot.name} seq={message.seq} text={message.text} thinking={message.thinking} steps={message.steps} sources={message.sources} doubts={message.doubts} onOpenSource={openSource} writing={writing} live={live} seconds={known} onAllow={(...answer) => onAllow(session, ...answer)}>
        <AnswerOutcome message={message} withFiles={withFiles} onRetry={onRetry} onContinue={onContinue} />
        {unsaved && <NotSavedNotice onCopy={() => void copy(plainMath(words))} />}
        {!writing && onRetry && <KeptNotice session={session} withFiles={withFiles} />}
        {!writing && (
          <div data-small className="flex flex-wrap items-center gap-1.5 text-[11px] text-text-muted">
            <time>{formatTime(message.created_at)}</time>
            {words && !unsaved && <IconButton size="sm" icon={Copy} label={t('chat.copy')} onClick={() => void copy(plainMath(words))} />}
            {message.text.trim() && <SaveAnswer text={message.text} sources={message.sources} />}
            {done && onRetry && <IconButton size="sm" icon={RefreshCw} label={t('chat.again')} onClick={onRetry} />}
            <Counts message={message} />
            {message.code === 'not_searched' && (
              <span data-tip={t('web.not_searched_tip')} className="ml-1.5 inline-flex items-center gap-1 whitespace-nowrap text-text-secondary">
                <GlobeOff className="size-3 shrink-0 text-warning" aria-hidden />
                {t('web.not_searched')}
              </span>
            )}
            {onRetry && <AllowWeb session={session} bot={bot} steps={message.steps} onRetry={onRetry} />}
          </div>
        )}
      </AnswerBody>
    </div>
  );
});
