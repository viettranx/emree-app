import { ChevronRight, SlidersHorizontal, type LucideIcon } from 'lucide-react';
import { useId, useState, type ReactNode } from 'react';
import { cn, FOCUS } from '../lib/class-names';

type Props = { title: string; icon?: LucideIcon; /** Something inside needs to be seen, so it cannot stay closed. */ needed?: boolean; children: ReactNode };

/** A part that is closed until somebody wants it. */
export function Fold({ title, icon: Icon = SlidersHorizontal, needed = false, children }: Props) {
  const [chosen, setChosen] = useState<boolean | null>(null);
  const open = chosen ?? needed;
  const part = useId();
  return (
    <section className="min-w-0 rounded-xl border border-border bg-surface-primary dark:bg-surface-secondary">
      <button type="button" aria-expanded={open} aria-controls={open ? part : undefined} onClick={() => setChosen(!open)} className={cn('flex w-full cursor-pointer items-center gap-2.5 rounded-xl px-3.5 py-2.5 text-left text-[13px] font-medium', FOCUS)}>
        <Icon className="size-3.5 shrink-0 text-text-secondary" aria-hidden />
        <span className="min-w-0 flex-1">{title}</span>
        <ChevronRight className={cn('size-3.5 shrink-0 text-text-secondary transition-transform duration-200 motion-reduce:transition-none', open && 'rotate-90')} aria-hidden />
      </button>
      {open && <div id={part} className="flex flex-col gap-4 border-t border-border px-3.5 py-3.5">{children}</div>}
    </section>
  );
}
