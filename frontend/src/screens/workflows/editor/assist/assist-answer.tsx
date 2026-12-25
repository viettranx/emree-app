import { Box, ChevronRight, ListOrdered, Puzzle, RotateCcw } from 'lucide-react';
import { use } from 'react';
import { State, type Answer, type Choice } from '../../../../api/localai/internal/flow/assist';
import { Button } from '../../../../components/button';
import { FailureCard } from '../../../../components/failure-card';
import { Note } from '../../../../components/note';
import { cn, FOCUS } from '../../../../lib/class-names';
import { OpenModels } from '../../../../lib/open-models';
import { t } from '../../../../lib/translate';
import { WaitingPill } from '../../../chat/running-pills';
import { TextBubble } from '../../../chat/text-bubble';
import { useAssistStore } from './assist-context';
import { isRunning, LiveSteps, PastSteps } from './assist-steps';

/** What the assistant says and does. `newest`: nothing came after it, so it can still be answered. */
export function AssistAnswer({ answer, newest }: { answer: Answer; newest: boolean }) {
  const store = useAssistStore();
  const { state, steps, text, choices, changes, failure } = answer;
  const live = state === State.Working;
  const silent = state === State.Done && !text && choices.length === 0 && changes.length === 0;
  return (
    <>
      <span className="sr-only">{t('assist.title')}</span>
      {live ? <LiveSteps steps={steps} /> : (steps.length > 0 || state === State.Stopped) && <PastSteps answer={answer} />}
      {text && <TextBubble text={text} writing={live} />}
      {live && !text && !steps.some(isRunning) && <WaitingPill label={t(steps.length > 0 ? 'assist.next' : 'assist.looking')} />}
      {silent && <TextBubble text={t('assist.nothing')} />}
      {newest && choices.map((choice, i) => <ChoiceButton key={i} choice={choice} onPick={() => void store.ask(choice.text, [])} />)}
      {failure && <Failed code={failure.code} message={failure.message_vi} newest={newest} />}
    </>
  );
}

function ChoiceButton({ choice: { text, hint }, onPick }: { choice: Choice; onPick: () => void }) {
  return (
    <button type="button" onClick={onPick} className={cn('flex w-full cursor-pointer items-center gap-2.5 rounded-xl border border-border bg-surface-primary px-3 py-2.5 text-left transition-colors hover:border-accent dark:bg-surface-secondary', FOCUS)}>
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <b className="block text-[13px] font-medium">{text}</b>
        {hint && <span className="block text-[12px] text-text-secondary">{hint}</span>}
      </span>
      <ChevronRight className="size-3.5 shrink-0 text-text-muted" aria-hidden />
    </button>
  );
}

function Failed({ code, message, newest }: { code: string; message: string; newest: boolean }) {
  const store = useAssistStore();
  const openModels = use(OpenModels);
  if (code !== 'too_much') {
    const other = { title: t('assist.failed_title'), text: message || t('error.unexpected'), again: code !== 'too_long' };
    return <FailureCard code={code} again={t('common.retry')} other={other}>{newest && <Button size="sm" icon={RotateCcw} onClick={store.again}>{t('common.retry')}</Button>}</FailureCard>;
  }
  return (
    <>
      <Note tone="warn" icon={Puzzle} title={t('assist.too_much_title')}><p>{message || t('assist.too_much_text')}</p></Note>
      {newest && (
        <div className="flex flex-col items-start gap-2">
          <Button icon={ListOrdered} onClick={() => void store.ask(t('assist.one_by_one'), [])}>{t('assist.one_by_one')}</Button>
          <Button icon={Box} onClick={openModels}>{t('assist.larger_model')}</Button>
        </div>
      )}
    </>
  );
}
