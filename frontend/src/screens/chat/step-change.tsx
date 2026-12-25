import { Minus, Plus, type LucideIcon } from 'lucide-react';
import type { Step } from '../../api/localai/internal/agent';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { plain } from './step-text';

/** Long content scrolls in here, also with the keyboard. */
export const SCROLL = cn('max-h-64 overflow-y-auto rounded-lg border border-border bg-surface-primary text-[12.5px] leading-5 text-text-primary', FOCUS);

/** The end of the last line is not a line of its own. */
const linesOf = (text: string) => plain(text).replace(/\n$/, '').split('\n');

/** What a change takes away and puts in, line by line. A new file is only its content. */
export function StepChange({ step: { tool, before, after, from, to } }: { step: Step }) {
  if (tool === 'create_file') {
    const lines = linesOf(after);
    return (
      <div tabIndex={0} role="group" aria-label={t('step.change')} className={SCROLL}>
        <Lines title={t('step.content', { n: String(lines.length) })} lines={lines} first={1} />
      </div>
    );
  }
  const takes = before !== '' || (from > 0 && from <= to); // an empty line can be taken away too
  return (
    <div tabIndex={0} role="group" aria-label={t('step.change')} className={SCROLL}>
      {takes && <Lines title={t('step.removed')} icon={Minus} look="bg-diff-del-bg" tone="text-diff-del" lines={linesOf(before)} first={from} />}
      {after !== '' && <Lines title={t(takes ? 'step.replaced' : 'step.added')} icon={Plus} look="bg-diff-add-bg" tone="text-diff-add" lines={linesOf(after)} first={from} />}
    </div>
  );
}

type LinesProps = { title: string; icon?: LucideIcon; look?: string; tone?: string; lines: string[]; first: number };

/** Plain text on purpose: what stands in a file is never read as markup. */
function Lines({ title, icon: Icon, look, tone = 'text-text-secondary', lines, first }: LinesProps) {
  return (
    <section aria-label={title} className="border-t border-border first:border-t-0">
      <h4 className={cn('flex items-center gap-1.5 px-2.5 py-1 text-[12px] font-semibold', tone)}>
        {Icon && <Icon className="size-3 shrink-0" aria-hidden />}
        {title}
      </h4>
      <div className={cn('py-1', look)}>
        {lines.map((line, i) => (
          <div key={i} className="flex items-start gap-2 px-2.5">
            <span className="min-w-6 shrink-0 select-none text-right tabular-nums text-text-secondary">{first + i}</span>
            {Icon && <span className={cn('w-2 shrink-0 select-none font-semibold', tone)} aria-hidden>{Icon === Minus ? '−' : '+'}</span>}
            <span className="min-w-0 flex-1 whitespace-pre-wrap [overflow-wrap:anywhere]">{line || ' '}</span>
          </div>
        ))}
      </div>
    </section>
  );
}
