import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export function Empty({ icon: Icon, title, text, action }: { icon: LucideIcon; title: string; text: string; action?: ReactNode }) {
  return (
    <div className="rounded-[var(--radius-panel)] border border-dashed border-border bg-surface-secondary/40 px-6 py-14 text-center">
      <div className="mx-auto mb-4 grid size-12 place-items-center rounded-xl bg-surface-tertiary text-text-muted">
        <Icon className="size-5 shrink-0" aria-hidden />
      </div>
      <p className="text-base font-semibold">{title}</p>
      <p className="mx-auto mt-1.5 max-w-md text-balance text-text-secondary">{text}</p>
      {action && <div className="mt-5 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  );
}
