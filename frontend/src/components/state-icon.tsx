import type { LucideIcon } from 'lucide-react';
import { cn, FOCUS } from '../lib/class-names';

const TONE = {
  ready: 'bg-success/12 text-success',
  info: 'bg-info/15 text-info',
  slow: 'bg-warning/15 text-warning',
  locked: 'bg-locked/12 text-locked',
  bad: 'bg-error/12 text-error',
};

/** A state is an icon; the tooltip says it in words, also for the keyboard. */
export function StateIcon({ icon: Icon, tone, label }: { icon: LucideIcon; tone: keyof typeof TONE; label: string }) {
  return (
    <span role="img" tabIndex={0} aria-label={label} data-tip={label} className={cn('grid size-7 shrink-0 place-items-center rounded-lg', TONE[tone], FOCUS)}>
      <Icon className="size-3.5 shrink-0" aria-hidden />
    </span>
  );
}
