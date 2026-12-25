import { Check } from 'lucide-react';
import { Fragment } from 'react';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';

const STEPS = ['report.step_file', 'report.step_columns', 'report.step_see'] as const;

/** Where the person is on the way to the report. */
export function FileSteps({ at }: { at: number }) {
  return (
    <ol aria-label={t('report.steps')} className="flex flex-wrap items-center justify-center gap-3 pb-1 text-[13px]">
      {STEPS.map((step, i) => (
        <Fragment key={step}>
          {i > 0 && <li className="h-px w-8 bg-border" aria-hidden />}
          <li aria-current={i === at ? 'step' : undefined} className={cn('flex items-center gap-2', i === at ? 'font-semibold text-text-primary' : 'text-text-secondary')}>
            <span className={cn('grid size-6 place-items-center rounded-full text-[12.5px] font-semibold', i < at ? 'bg-success/15 text-success-text' : i === at ? 'bg-accent-fill text-on-accent' : 'bg-surface-tertiary')}>{i < at ? <Check className="size-3" role="img" aria-label={t('report.step_done')} /> : i + 1}</span>
            {t(step)}
          </li>
        </Fragment>
      ))}
    </ol>
  );
}
