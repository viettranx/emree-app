import type { ReactNode } from 'react';

/** One of the three numbered parts of an assistant. */
export function EditorCard({ n, title, text, children }: { n: number; title: string; text: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary">
      <div className="mb-3 flex items-start gap-3">
        <span className="grid size-7 shrink-0 place-items-center rounded-full bg-accent-fill text-[13px] font-bold text-on-accent" aria-hidden>{n}</span>
        <div className="min-w-0 flex-1">
          <h2 className="text-[15px] font-semibold leading-7">{title}</h2>
          <p className="text-caption text-text-muted">{text}</p>
        </div>
      </div>
      {children}
    </section>
  );
}
