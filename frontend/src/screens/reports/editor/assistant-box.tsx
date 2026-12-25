import { Check, CircleAlert, Pencil, Send, Sparkles, Square } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../../components/button';
import { Spinner } from '../../../components/spinner';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { useDraft, useDraftStore } from './editor-context';

/** The person says what to change. What the assistant makes of it is a draft until it is kept. */
export function AssistantBox() {
  const store = useDraftStore();
  const proposal = useDraft((state) => state.draft.proposal);
  const { asking, asked, said, why } = useDraft((state) => state);
  const [text, setText] = useState('');
  const { busy, run } = useAction();
  const send = () => {
    if (!text.trim() || asking || proposal) return;
    void store.ask(text.trim());
    setText('');
  };
  const accept = (keep: boolean) => void run(() => store.accept(keep), keep ? t('report.kept') : undefined);
  const round = `grid size-8 shrink-0 cursor-pointer place-items-center rounded-lg disabled:cursor-not-allowed disabled:opacity-40 ${FOCUS}`;
  return (
    <section aria-label={t('report.assistant')} className="flex max-h-[60%] shrink-0 flex-col gap-2.5 overflow-y-auto border-t border-border p-3">
      {asked && <p className="ml-auto max-w-[92%] rounded-2xl rounded-br-sm border border-accent/40 bg-accent/10 px-3 py-2 text-[13px] [overflow-wrap:anywhere]">{asked}</p>}
      {asking && <p role="status" className="flex items-center gap-2 text-[13px] text-text-secondary"><Spinner />{t('report.asking')}</p>}
      {why && <p role="alert" className="flex items-start gap-2 text-[13px] text-text-primary"><CircleAlert className="mt-0.5 size-3.5 shrink-0 text-error" aria-hidden />{why}</p>}
      {said && !proposal && <p role="status" className="text-[13px] leading-[1.6] text-text-secondary [overflow-wrap:anywhere]">{said}</p>}
      {proposal && (
        <div role="group" aria-label={t('report.proposal')} className="rounded-xl border border-accent/50 bg-surface-primary p-3">
          <p className="mb-1 flex items-center gap-2 text-[13px] font-semibold"><Pencil className="size-3.5 shrink-0 text-accent" aria-hidden />{t('report.proposal')}</p>
          {proposal.text && <p className="text-[13px] leading-[1.6] text-text-secondary [overflow-wrap:anywhere]">{proposal.text}</p>}
          <ul className="flex flex-col text-[13px] leading-[1.6]">{proposal.changes.map((change) => <li key={change} className="[overflow-wrap:anywhere]">{change}</li>)}</ul>
          <div className="mt-2.5 flex justify-end gap-2">
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => accept(false)}>{t('report.drop')}</Button>
            <Button size="sm" variant="primary" icon={Check} loading={busy} onClick={() => accept(true)}>{t('report.keep')}</Button>
          </div>
        </div>
      )}
      <div className="flex shrink-0 items-end gap-2 rounded-xl border border-accent/50 bg-surface-primary py-1.5 pl-3 pr-1.5 focus-within:border-accent">
        <Sparkles className="size-3.5 shrink-0 self-center text-accent" aria-hidden />
        <textarea
          rows={text.length > 34 ? 3 : 1}
          value={text}
          disabled={!!proposal}
          aria-label={t('report.ask')}
          placeholder={t(proposal ? 'report.ask_wait' : 'report.ask_hint')}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            // 229: an input method is still putting a letter together.
            if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return;
            event.preventDefault();
            send();
          }}
          className="min-h-8 min-w-0 flex-1 resize-none bg-transparent py-1.5 text-[13px] leading-5 outline-none placeholder:text-text-muted"
        />
        {asking
          ? <button type="button" aria-label={t('chat.stop')} data-tip={t('chat.stop')} onClick={store.stopAsking} className={cn(round, 'text-error hover:bg-surface-tertiary')}><Square className="size-3.5" aria-hidden /></button>
          : <button type="button" aria-label={t('chat.send')} data-tip={t('chat.send')} disabled={!text.trim() || !!proposal} onClick={send} className={cn(round, 'bg-accent-fill text-on-accent hover:bg-accent-fill-hover')}><Send className="size-3.5" aria-hidden /></button>}
      </div>
    </section>
  );
}
