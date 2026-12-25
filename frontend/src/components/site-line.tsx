import type { ReactNode } from 'react';
import { cn } from '../lib/class-names';

/** The first letter of a website. Its real picture is never fetched: that would be a request nobody asked for. */
export function SiteTile({ host }: { host: string }) {
  return (
    <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-surface-tertiary text-[13px] font-bold uppercase text-text-secondary" aria-hidden>
      {host.replace(/^www\./, '')[0] ?? '?'}
    </span>
  );
}

type Props = { host: string; /** A quiet line below. */ detail?: ReactNode; framed?: boolean; children?: ReactNode };

/** A website: its name and what is known about it. Everything in it comes from the web, so it is only ever text. */
export function SiteLine({ host, detail, framed = false, children }: Props) {
  return (
    <div className={cn('flex min-w-0 items-center gap-3 text-text-primary', framed && 'rounded-xl border border-border bg-surface-primary px-3 py-2.5')}>
      <SiteTile host={host} />
      <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <b className="block font-semibold">{host}</b>
        {detail && <span className="block text-caption text-text-secondary">{detail}</span>}
      </div>
      {children}
    </div>
  );
}
