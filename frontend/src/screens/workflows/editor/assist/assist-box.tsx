import { X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { IconButton } from '../../../../components/icon-button';
import { t } from '../../../../lib/translate';
import { isBlank, toMessage, type Draft } from '../../../chat/draft';
import { MessageField, type FieldHandle } from '../../../chat/message-field';
import { SendButton, StopButton } from '../../../chat/send-button';
import { ModelLogo } from '../../../models/model-logo';
import { useModels } from '../../../models/models-context';
import { indexOfNote } from '../canvas-nodes';
import { useEditor, useEditorStore } from '../editor-context';
import { shownDrawing } from '../editor-store';
import { useAssist, useAssistStore } from './assist-context';

/** Where the person writes. The field is the one of the chat, so an input method for Vietnamese loses nothing here either. */
export function AssistBox({ onSent }: { onSent: () => void }) {
  const store = useAssistStore();
  const editor = useEditorStore();
  const field = useRef<FieldHandle>(null);
  const [draft, setDraft] = useState(store.typed);
  const live = useAssist((state) => state.live !== null);
  const about = useEditor((state) => state.nodes).filter((id) => indexOfNote(id) < 0);
  const length = useAssist((state) => state.said.length);
  // Also after a press on a button that went away with it, such as a suggestion.
  useEffect(() => {
    if (length === 0 || document.activeElement === document.body) field.current?.focus({ preventScroll: true });
  }, [length]);

  const change = (next: Draft) => {
    store.typed = next;
    setDraft(next);
  };
  const send = () => {
    // Enter can come before React has drawn the last change, so what is stored is asked and not what is drawn.
    const { text } = toMessage(store.typed);
    if (!text || store.state.live) return;
    void store.ask(text, about);
    field.current?.write([]);
    editor.select([]); // it was about one message
    onSent();
  };
  return (
    <div className="shrink-0 px-3 pb-3 pt-1">
      <div className="overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-primary shadow-[var(--shadow-1)] transition-colors focus-within:border-accent/45 dark:bg-surface-secondary">
        {about.length > 0 && <About ids={about} onDrop={() => { editor.select([]); field.current?.focus(); }} />}
        <MessageField ref={field} start={store.typed} blank={draft.length === 0} label={t('assist.message')} placeholder={t('assist.message')} locked={false} onChange={change} onSend={send} />
        <div className="flex items-center gap-1.5 pb-2 pl-3 pr-2">
          <ModelLine />
          {live ? <StopButton onStop={() => { store.stop(); field.current?.focus(); }} /> : <SendButton disabled={isBlank(draft)} onSend={send} />}
        </div>
      </div>
    </div>
  );
}

function About({ ids, onDrop }: { ids: string[]; onDrop: () => void }) {
  const title = useEditor((state) => shownDrawing(state).cards[ids[0] ?? '']?.title) ?? '';
  const text = ids.length === 1 ? t('assist.about', { name: title }) : t('assist.about_many', { n: String(ids.length) });
  return (
    <div className="flex px-3 pt-2.5">
      <span className="inline-flex min-w-0 max-w-full items-center gap-1 rounded-full border border-accent/35 bg-accent/10 py-0.5 pl-2.5 pr-1 text-[12px]">
        <span className="truncate" title={text}>{text}</span>
        <IconButton icon={X} size="sm" label={t('assist.about_drop')} className="size-5! rounded-full!" onClick={onDrop} />
      </span>
    </div>
  );
}

/** Who answers: the model of the newest answer, before that the one this machine uses for chats. */
function ModelLine() {
  const used = useAssist(({ live, said }) => live?.model || said.reduce((last, one) => (one.kind === 'answer' && one.answer.model) || last, ''));
  const model = useModels(({ view }) => (view.status === 'ready' ? (view.data.models.find((one) => one.id === used) ?? view.data.models.find((one) => one.installed && one.used_for.includes('chat'))) : undefined));
  return (
    <span className="inline-flex min-w-0 flex-1 items-center gap-1.5 text-[12px] text-text-secondary">
      {model && <><ModelLogo family={model.family} size="xs" /><span className="truncate" title={model.name}>{model.name}</span></>}
    </span>
  );
}
