import { Fragment } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { State, type Message } from '../../api/localai/internal/workflows/chat';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { Answer, PersonMessage } from './messages';
import type { useAnswerStep } from './use-answer-step';

type Props = { session: string; bot: Bot; messages: Message[]; onRetry: () => void; onContinue: () => void; onAllow: ReturnType<typeof useAnswerStep> };

export function Thread({ session, bot, messages, onRetry, onContinue, onAllow }: Props) {
  // An answer that is being written, or failed, does not say how far back the bot could read.
  const newest = messages.findLast(({ role, state }) => role === 'assistant' && state !== State.Writing && state !== State.Failed);
  const seenFrom = newest?.seen_from ?? 1;
  return messages.map((message, i) => (
    <Fragment key={message.seq}>
      {seenFrom > 1 && message.seq === seenFrom && <SeenFrom />}
      {message.role === 'user' ? (
        <PersonMessage session={session} message={message} />
      ) : (
        <Answer session={session} bot={bot} message={message} withFiles={(messages[i - 1]?.files ?? []).length > 0} onRetry={i === messages.length - 1 ? onRetry : undefined} onContinue={i === messages.length - 1 ? onContinue : undefined} onAllow={onAllow} />
      )}
    </Fragment>
  ));
}

function SeenFrom() {
  return (
    <div className="mb-[18px] flex items-center gap-3 text-caption text-text-muted">
      <span className="h-px flex-1 bg-border" />
      <span tabIndex={0} data-tip={t('chat.seen_from_tip')} aria-description={t('chat.seen_from_tip')} className={`rounded ${FOCUS}`}>{t('chat.seen_from')}</span>
      <span className="h-px flex-1 bg-border" />
    </div>
  );
}
