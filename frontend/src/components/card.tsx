import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export function Card({ title, icon: Icon, actions, children }: { title?: string; icon?: LucideIcon; /** Small buttons at the end of the title. */ actions?: ReactNode; children: ReactNode }) {
  return (
    <section className="min-w-0 rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary">
      {title && (
        <div className="mb-2.5 flex flex-wrap items-center gap-2">
          <h3 className="flex flex-1 items-center gap-2 text-[14.5px] font-semibold">
            {Icon && <Icon className="size-4 shrink-0 text-accent" aria-hidden />}
            {title}
          </h3>
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}
