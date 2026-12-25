import { Brain, Mic, Paperclip } from 'lucide-react';
import { useCallback, useEffect, useEffectEvent, useImperativeHandle, useRef, useState, type Ref } from 'react';
import { IconButton } from '../../components/icon-button';
import { Spinner } from '../../components/spinner';
import { useToast } from '../../components/toast';
import { takesFiles } from '../../lib/block-file-drop';
import { messageOf } from '../../lib/call';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAppEvent, type FileDropped } from '../../lib/use-app-event';
import type { Bot } from '../../api/localai/internal/bots';
import { useChat, useChatStore } from './chat-context';
import { isBlank, MAX_FILES, pillsOf, withOldestGone, type Draft } from './draft';
import { FolderButton } from './folder-button';
import { useDictation } from '../../voice/use-dictation';
import { VoiceRow } from '../../voice/voice-row';
import { MessageField, type FieldHandle } from './message-field';
import { SendButton, StopButton } from './send-button';
import { WebButton, WebNote } from './web-button';

export type SendAnswer = 'sent' | 'refused' | 'file_gone';
export type ComposerHandle = Pick<FieldHandle, 'focus'> & { write: (text: string) => void };

type Props = {
  ref: Ref<ComposerHandle>;
  /** The conversation whose draft this is; '' is the new one. */
  session: string;
  /** The assistant that gets the message. */
  bot: Bot;
  think: boolean;
  onThink: (think: boolean) => void;
  writing: boolean;
  /** The text stays until the message was taken. */
  onSend: (draft: Draft) => Promise<SendAnswer>;
  onStop: () => void;
};

export function Composer({ ref, session, bot, think, onThink, writing, onSend, onStop }: Props) {
  const store = useChatStore();
  const toast = useToast();
  const field = useRef<FieldHandle>(null);
  const [draft, setDraft] = useState(() => store.drafts.get(session) ?? []);
  const [sending, setSending] = useState(false);
  const picking = useChat((state) => state.picking);
  const pills = pillsOf(draft);
  const canSend = (what: Draft) => !isBlank(what) && !sending && picking !== session && !pillsOf(what).some(({ gone }) => gone);

  const change = (next: Draft) => {
    setDraft(next);
    store.drafts.set(session, next);
  };

  useImperativeHandle(ref, () => ({
    focus: (options) => field.current?.focus(options),
    write: (text) => {
      field.current?.write([text]);
      field.current?.focus();
    },
  }));

  // A file can be ready after the person went to another conversation; the store then puts it into the draft there.
  useEffect(() => store.showDraft(session, (pill, instead) => field.current?.insert(pill, instead)), [store, session]);

  const send = async () => {
    // Enter can come before React has drawn the last change, so the stored draft is asked and not the drawn one.
    const now = store.drafts.get(session) ?? [];
    if (!canSend(now)) return;
    setSending(true);
    const answer = await onSend(now);
    setSending(false);
    if (answer === 'sent') {
      field.current?.write([]);
      store.drafts.delete(session);
    } else if (answer === 'file_gone') field.current?.write(withOldestGone(now));
  };

  const voice = useDictation({
    onWords: (words, now) => {
      field.current?.say(words);
      if (now) void send();
    },
    onProblem: (message) => toast(message, 'err'),
  });
  const listening = voice.state !== 'off';
  const listen = () => {
    field.current?.focus();
    voice.start();
  };

  const pick = (instead?: string) => store.pick(session, instead).catch((error: unknown) => toast(messageOf(error), 'err'));

  const take = useEffectEvent(({ part, files }: FileDropped) => {
    if (part !== 'chat' || sending || listening) return;
    const free = MAX_FILES - pills.length;
    if (files.length > free) toast(t('file.enough', { n: String(MAX_FILES) }), 'err');
    if (free > 0) void store.take(session, files.slice(0, free).map(({ token }) => token), (error) => toast(messageOf(error), 'err'));
  });
  useAppEvent('file.dropped', useCallback((dropped: FileDropped) => take(dropped), []));

  return (
    <div className="shrink-0 px-4 pb-4 pt-1">
      <WebNote session={session} bot={bot} />
      <div {...takesFiles('chat')} className="mx-auto max-w-[660px] [&.file-drop-target-active]:border-accent [&.file-drop-target-active]:bg-accent/10 overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-secondary shadow-[0_8px_24px_rgb(0_0_0/0.16)] transition-colors focus-within:border-accent/45">
        <MessageField ref={field} start={draft} blank={draft.length === 0} placeholder={t('chat.placeholder', { name: bot.name })} locked={sending} onChange={change} onSend={() => (listening ? voice.end('send') : void send())} onEscape={listening ? () => voice.end('cancel') : undefined} onAgain={(token) => void pick(token)} />
        {/* The first icon stands under the first letter. */}
        <div className="flex items-center gap-1 pb-2 pl-1 pr-2">
          {listening ? <VoiceRow voice={voice} /> : (
            <>
              <IconButton
                icon={Paperclip}
                label={pills.length < MAX_FILES ? t('file.pick') : t('file.enough', { n: String(MAX_FILES) })}
                disabled={picking !== null || sending || pills.length >= MAX_FILES}
                // The caret stays where the file is to go.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => void pick()}
              />
              <IconButton
                icon={Brain}
                label={t('chat.think')}
                data-tip={t(think ? 'chat.think_on' : 'chat.think_off')}
                aria-pressed={think}
                className={cn(think && 'bg-accent/15! text-accent! ring-1 ring-inset ring-accent/40')}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => onThink(!think)}
              />
              <FolderButton bot={bot} />
              <WebButton session={session} bot={bot} />
              <span className="flex-1" />
              {picking === session && (
                <span role="status" className="inline-flex items-center gap-1.5 px-1.5 text-[12.5px] text-text-secondary">
                  <Spinner />
                  {t('file.reading')}
                </span>
              )}
              <IconButton icon={Mic} label={t('voice.start')} disabled={sending} onMouseDown={(event) => event.preventDefault()} onClick={listen} />
              {writing ? <StopButton onStop={onStop} /> : <SendButton disabled={!canSend(draft)} onSend={() => void send()} />}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
