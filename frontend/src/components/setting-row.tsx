import type { ReactNode } from 'react';

/** A setting: what it is on the left, its control on the right. */
export function SettingRow({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-4 border-t border-border py-3.5 first:border-t-0 first:pt-0 last:pb-0">
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{title}</b>
        {hint && <span className="block text-caption text-text-muted">{hint}</span>}
      </div>
      <div className="flex max-w-72 shrink-0 justify-end">{children}</div>
    </div>
  );
}
