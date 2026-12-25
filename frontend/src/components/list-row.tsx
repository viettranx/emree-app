import type { LucideIcon } from 'lucide-react';
import { isValidElement, type ReactElement, type ReactNode } from 'react';
import { cn, TONE } from '../lib/class-names';

type Props = { icon: LucideIcon | ReactElement; tone: keyof typeof TONE; title: string; detail: ReactNode; framed?: boolean; children?: ReactNode };

/** A thing with an icon or a small picture, a name and a detail: a line in a list, or framed when it stands alone in a dialog. */
export function ListRow({ icon: Icon, tone, title, detail, framed = false, children }: Props) {
  return (
    <div
      className={cn(
        'flex min-w-0 items-center gap-3',
        framed ? 'rounded-xl border border-border bg-surface-primary px-3 py-2.5 text-text-primary' : 'border-t border-border py-3 first:border-t-0 first:pt-0 last:pb-0',
      )}
    >
      {isValidElement(Icon) ? Icon : <Icon className={cn('size-5 shrink-0', TONE[tone])} aria-hidden />}
      <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <b className="block font-semibold">{title}</b>
        <span className="block text-caption text-text-muted">{detail}</span>
      </div>
      {children && <div className="flex shrink-0 items-center gap-1.5">{children}</div>}
    </div>
  );
}
