import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { cn, TONE } from '../lib/class-names';

const FRAME = {
  err: 'border-error/35 bg-error/10',
  warn: 'border-warning/40 bg-warning/10',
  ok: 'border-success/35 bg-success/10',
  info: 'border-info/35 bg-info/10',
  muted: 'border-border bg-surface-secondary',
};

type Props = { tone: keyof typeof FRAME; icon: LucideIcon; title?: string; children: ReactNode; action?: ReactNode };

export function Note({ tone, icon: Icon, title, children, action }: Props) {
  return (
    <div role={tone === 'err' ? 'alert' : undefined} className={cn('flex items-start gap-2.5 rounded-xl border px-3.5 py-3 text-[13px] leading-5 text-text-primary', FRAME[tone])}>
      <Icon className={cn('mt-0.5 size-4 shrink-0', TONE[tone])} aria-hidden />
      <div className="min-w-0 flex-1">
        {title && <b className="block font-semibold">{title}</b>}
        {children}
      </div>
      {action && <div className="flex shrink-0 items-center gap-2 self-center">{action}</div>}
    </div>
  );
}
