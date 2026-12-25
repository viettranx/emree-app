import { CircleAlert, RotateCcw, Send, Square } from 'lucide-react';
import { useRef, useState, type KeyboardEvent } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { AnswerOutcome } from '../chat/answer-outcome';
import { ChatLocked } from '../chat/chat-locked';
import { AnswerBody, PersonBubble } from '../chat/bubbles';
import { useAnswerStep } from '../chat/use-answer-step';
import { useStickToBottom } from '../chat/use-stick-to-bottom';
import { useChatBlock } from '../models/chat-ready';
import { BotAvatar } from './bot-avatar';
import { useTrial } from './use-trial';

/** Beside the editor: talks with the assistant as it is written right now. */
export function TrialPanel({ bot }: { bot: Bot }) {
  const { exchanges, live, refused, writing, ask, stop, clear } = useTrial(bot);
  const [text, setText] = useState('');
  const field = useRef<HTMLInputElement>(null);
  const { box, content, toBottom } = useStickToBottom();
  const block = useChatBlock();
  const answerStep = useAnswerStep();

  const send = async () => {
    const question = text.trim();
    if (!question || writing) return;
    setText('');
    toBottom(false);
    // Refused: the question goes back, unless the person already writes another one.
    if (!(await ask(question))) setText((now) => now || question);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    // While a Vietnamese letter is being composed, Enter belongs to the input method. Safari only tells by the code 229.
    if (event.key !== 'Enter' || event.nativeEvent.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    void send();
  };
  const press = (action: () => void) => () => {
    action();
    field.current?.focus(); // the button that was pressed changes or goes away
  };

  return (
    <aside aria-label={t('trial.title')} className="flex w-[330px] shrink-0 flex-col border-l border-border max-[1180px]:w-[270px]">
      <div className="flex items-center gap-2 border-b border-border px-4 py-2.5">
        <div className="min-w-0 flex-1">
          <h2 className="font-semibold">{t('trial.title')}</h2>
          <p className="text-caption text-text-muted">{t('trial.text')}</p>
        </div>
        {exchanges.length > 0 && <IconButton size="sm" icon={RotateCcw} label={t('trial.clear')} onClick={press(clear)} />}
      </div>
      <div ref={box} className="relative min-h-0 flex-1 overflow-y-auto px-3.5">
        <div ref={content} role="log" aria-label={t('trial.log')} className="flex min-h-full flex-col justify-end gap-4 py-3.5">
          {exchanges.length === 0 && !refused && (
            <div className="my-auto flex flex-col items-center gap-3 text-center text-[13px] text-text-secondary">
              <BotAvatar face={bot.avatar} size="lg" />
              <p className="max-w-52 text-balance">{t('trial.empty')}</p>
            </div>
          )}
          {exchanges.map(({ key, question, answer }) => (
            <div key={key} className="flex flex-col gap-4">
              <div className="flex justify-end"><PersonBubble>{question}</PersonBubble></div>
              <div className="flex min-w-0 items-start gap-2">
                <BotAvatar face={bot.avatar} size="sm" />
                <AnswerBody
                  name={bot.name}
                  seq={answer?.seq ?? live?.seq ?? 0}
                  text={answer?.text}
                  thinking={answer?.thinking}
                  steps={answer?.steps}
                  sources={answer?.sources}
                  doubts={answer?.doubts}
                  writing={!answer}
                  live={answer ? undefined : live}
                  onAllow={(...said) => {
                    field.current?.focus({ preventScroll: true }); // the pressed button goes away
                    return answerStep(key, ...said);
                  }}
                >
                  {answer && <AnswerOutcome message={answer} withFiles={false} />}
                </AnswerBody>
              </div>
            </div>
          ))}
          {refused && <Note tone="err" icon={CircleAlert}>{refused}</Note>}
        </div>
      </div>
      {block && !writing ? <ChatLocked why={block} narrow /> : (
        <div className="flex gap-2 border-t border-border p-3">
          <input
            ref={field}
            value={text}
            onChange={(event) => setText(event.target.value)}
            onKeyDown={onKeyDown}
            placeholder={t('trial.placeholder')}
            aria-label={t('trial.placeholder')}
            className={`h-9 min-w-0 flex-1 rounded-[var(--radius-control)] border border-border bg-surface-primary px-3 text-body placeholder:text-text-muted ${FOCUS}`}
          />
          {writing
            ? <IconButton icon={Square} label={t('chat.stop')} className="text-error!" onClick={press(stop)} />
            : <IconButton icon={Send} label={t('chat.send')} disabled={!text.trim()} onClick={press(() => void send())} />}
        </div>
      )}
    </aside>
  );
}
