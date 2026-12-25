import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { cn, FOCUS } from '../lib/class-names';

const TONE = {
  plain: 'bg-surface-tertiary text-text-secondary',
  info: 'border border-info/35 bg-surface-primary text-info',
  slow: 'border border-warning/45 bg-surface-primary text-warning-text',
  locked: 'border border-locked/35 bg-surface-primary text-locked',
  ready: 'border border-success/35 bg-surface-primary text-success-text',
};

type Props = { icon?: LucideIcon; tone?: keyof typeof TONE; tip?: string; children: ReactNode };

/** One short fact. */
export function Pill({ icon: Icon, tone = 'plain', tip, children }: Props) {
  return (
    <span
      tabIndex={tip ? 0 : undefined}
      data-tip={tip}
      aria-description={tip}
      className={cn('inline-flex min-h-6 max-w-full items-center gap-1 rounded-full px-2 py-0.5 text-caption font-medium tabular-nums', TONE[tone], tip && FOCUS)}
    >
      {Icon && <Icon className="size-3 shrink-0" aria-hidden />}
      <span>{children}</span>
    </span>
  );
}
