import type { LucideIcon } from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';
import { cn } from '../lib/class-names';
import { PANEL } from './page-panel';
import { PrivacyFooter } from './privacy-footer';

const TONE = { warn: 'bg-warning/15 text-warning-text', ok: 'bg-success/12 text-success', info: 'bg-info/15 text-info' };

type Props = { icon: LucideIcon; tone: keyof typeof TONE; title: string; text: string; children?: ReactNode };

/** One message that takes the whole window, when nothing else in the app can be used. */
export function FullPage({ icon: Icon, tone, title, text, children }: Props) {
  const heading = useRef<HTMLHeadingElement>(null);
  // What had focus is gone or hidden; this also makes a screen reader read the page.
  useEffect(() => heading.current?.focus(), [title]);
  return (
    <>
      <div className="flex min-h-0 flex-1 p-2.5 pb-1.5">
        <main className={`${PANEL} canvas-dots flex-1`}>
          <div className="window-drag flex min-h-0 flex-1 flex-col overflow-y-auto">
            <div className="m-auto flex w-full max-w-[560px] flex-col gap-4 p-6 [--wails-draggable:no-drag]">
              <div className={cn('grid size-12 place-items-center rounded-xl', TONE[tone])}>
                <Icon className="size-5 shrink-0" aria-hidden />
              </div>
              <h1 ref={heading} tabIndex={-1} className="text-[26px] font-bold leading-tight tracking-tight outline-none">{title}</h1>
              <p className="max-w-[62ch] text-[15px] leading-relaxed text-text-secondary">{text}</p>
              {children}
            </div>
          </div>
        </main>
      </div>
      <PrivacyFooter />
    </>
  );
}
