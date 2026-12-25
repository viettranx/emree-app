import { ArrowUp } from 'lucide-react';
import { useId, type KeyboardEvent, type Ref } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { formatCount, lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { StopButton } from '../chat/send-button';

/** The limit of internal/knowledge/ask.go. */
const MOST = 2000;

type Props = { field: Ref<HTMLTextAreaElement>; value: string; onChange: (value: string) => void; running: boolean; onAsk: (question: string) => void; onStop: () => void; autoFocus?: boolean };

/** Where a question to the set is written. While one is being answered the next can be typed, but not sent. */
export function AskBox({ field, value, onChange, running, onAsk, onStop, autoFocus }: Props) {
  const wrong = useId();
  const over = lettersOver(value, MOST);
  const ready = value.trim() !== '' && !over && !running;
  const ask = () => ready && onAsk(value.trim());
  const onKeyDown = (event: KeyboardEvent) => {
    // While a Vietnamese letter is being composed, Enter belongs to the input method. Safari only tells by the code 229.
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    ask();
  };
  return (
    <div>
      <div className={cn('flex items-end gap-2 rounded-xl border bg-surface-primary py-2 pl-4 pr-2 shadow-[var(--shadow-1)] transition-colors dark:bg-surface-secondary', over ? 'border-error' : 'border-border focus-within:border-accent')}>
        <textarea
          ref={field}
          rows={1}
          autoFocus={autoFocus}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          onKeyDown={onKeyDown}
          placeholder={t('knowledge.ask_placeholder')}
          aria-label={t('knowledge.ask_label')}
          aria-invalid={over ? true : undefined}
          aria-describedby={over ? wrong : undefined}
          spellCheck={false}
          className="field-sizing-content max-h-36 min-w-0 flex-1 resize-none bg-transparent py-1.5 text-[15px] leading-6 outline-none placeholder:text-text-muted"
        />
        {running ? <StopButton onStop={onStop} /> : (
          <button type="button" onClick={ask} disabled={!ready} aria-label={t('knowledge.ask')} data-tip={t('knowledge.ask')} className={cn('grid size-9 shrink-0 cursor-pointer place-items-center rounded-lg bg-accent-fill text-on-accent transition-colors hover:bg-accent-fill-hover disabled:cursor-not-allowed disabled:opacity-30', FOCUS)}>
            <ArrowUp className="size-4" aria-hidden />
          </button>
        )}
      </div>
      {over > 0 && <p id={wrong} role="alert" className="mt-1 text-caption text-error">{t('field.too_long', { n: formatCount(over) })}</p>}
    </div>
  );
}
