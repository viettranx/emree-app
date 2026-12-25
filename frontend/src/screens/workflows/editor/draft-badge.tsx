import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import type { Mark } from './preview';

/** How a node of a draft is drawn. What is taken away stays to be seen, but faded. */
export const DRAFT_FRAME: Record<Mark, string> = {
  add: 'border-2 border-dashed border-success',
  change: 'border-2 border-dashed border-warning',
  remove: 'border-2 border-dashed border-error opacity-55',
};
const TONE: Record<Mark, string> = { add: 'border-success text-success-text', change: 'border-warning text-warning-text', remove: 'border-error text-error' };

export const tellMark = (mark: Mark) => t(`assist.mark_${mark}`);

/** What the draft does with this node, in one word. From far away it is larger, as the name is. */
export function DraftBadge({ mark, far }: { mark: Mark; far: boolean }) {
  return <span className={cn('absolute right-2.5 rounded-full border bg-surface-popover font-semibold', far ? '-top-5 px-3 text-[20px] leading-8' : '-top-3 px-2 text-[12px] leading-5', TONE[mark])}>{tellMark(mark)}</span>;
}
