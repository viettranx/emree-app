import { Plus } from 'lucide-react';
import { useId, useRef } from 'react';
import { LetterCount } from '../../components/text-field';
import { cn, FOCUS } from '../../lib/class-names';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { MOST, tooLong } from './character';

const LINES = ['short', 'warm', 'advice', 'ask'] as const;

/** The text that makes an assistant what it is. Everything round the box only helps to fill it. */
export function SoulBox({ value, onChange, rows }: { value: string; onChange: (value: string) => void; rows: number }) {
  const box = useRef<HTMLTextAreaElement>(null);
  const id = useId();
  const over = lettersOver(value, MOST.soul);
  const add = (line: string) => {
    onChange(`${value.trimEnd()}\n- ${line}`.trimStart());
    // The new line is drawn first; then it is shown.
    requestAnimationFrame(() => box.current?.scrollTo({ top: box.current.scrollHeight }));
  };
  return (
    <div>
      <div className={cn('overflow-hidden rounded-xl border bg-surface-primary transition-colors focus-within:border-accent', over ? 'border-error' : 'border-border')}>
        <textarea
          ref={box}
          rows={rows}
          value={value}
          spellCheck={false}
          onChange={(event) => onChange(event.target.value)}
          aria-label={t('bots.soul')}
          aria-invalid={over > 0 || undefined}
          aria-describedby={over ? id : undefined}
          placeholder={t('bots.soul_placeholder')}
          className="block w-full resize-y bg-transparent px-4 py-3.5 text-[14.5px] leading-[1.7] outline-none placeholder:text-text-muted"
        />
        <div className="border-t border-border bg-surface-secondary px-3 pb-3 pt-2">
          <div className="mb-1.5 flex items-center justify-between gap-3">
            <span className="text-caption text-text-secondary">{t('bots.quick')}</span>
            <LetterCount text={value} most={MOST.soul} />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {LINES.map((line) => (
              <button key={line} type="button" onClick={() => add(t(`bots.quick_${line}_text`))} data-tip={t(`bots.quick_${line}_text`)} className={cn('inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-border bg-surface-primary px-2.5 text-[12.5px] font-medium text-text-secondary transition-colors hover:border-accent/40 hover:text-text-primary', FOCUS)}>
                <Plus className="size-3 shrink-0 text-accent" aria-hidden />
                {t(`bots.quick_${line}`)}
              </button>
            ))}
          </div>
        </div>
      </div>
      {over > 0 && <p id={id} role="alert" className="mt-2 text-[13px] text-error">{tooLong(over)}</p>}
    </div>
  );
}
