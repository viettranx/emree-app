import { ArrowDown, ArrowUp, CircleHelp, Eye, EyeOff, GripVertical } from 'lucide-react';
import { useState } from 'react';
import { IconButton } from '../../../components/icon-button';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import type { Block } from '../report-api';
import { iconOf } from '../report-looks';

type Props = {
  block: Block;
  chosen: boolean;
  locked: boolean;
  first: boolean;
  last: boolean;
  dragged: boolean;
  /** What is dragged would come before this one. */
  target: boolean;
  onChoose: () => void;
  onMove: (by: 1 | -1) => void;
  onHide: () => void;
  onTitle: (title: string) => void;
  onDrag: () => void;
  onOver: () => void;
  onDrop: () => void;
};

/** One part in the list. It is moved by dragging, by its buttons, or with Alt and an arrow key; pressing the chosen one again renames it. */
export function BlockRow({ block, chosen, locked, first, last, dragged, target, onChoose, onMove, onHide, onTitle, onDrag, onOver, onDrop }: Props) {
  const { title, icon, hidden, missing } = block;
  const [renaming, setRenaming] = useState(false);
  const Icon = iconOf(icon);
  if (missing) {
    const why = t('report.part_missing', { name: missing });
    return (
      <li tabIndex={0} data-tip={why} aria-label={`${title}. ${why}`} className={cn('flex items-start gap-2 rounded-xl py-2 pl-[27px] pr-2 text-text-muted', FOCUS)}>
        <Icon className="mt-0.5 size-3.5 shrink-0" aria-hidden />
        <span className="min-w-0 flex-1 text-[13px] leading-[1.45] [overflow-wrap:anywhere]">{title}</span>
        <CircleHelp className="mr-1.5 mt-0.5 size-3.5 shrink-0" aria-hidden />
      </li>
    );
  }
  const small = 'size-7!';
  const rename = (next: string) => {
    setRenaming(false);
    if (next.trim() && next.trim() !== title) onTitle(next.trim());
  };
  return (
    <li
      draggable={!locked && !renaming}
      onDragStart={(event) => { event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', title); onDrag(); }}
      onDragOver={(event) => { event.preventDefault(); onOver(); }}
      onDrop={(event) => { event.preventDefault(); onDrop(); }}
      onKeyDown={(event) => {
        const by = event.altKey ? ({ ArrowUp: -1, ArrowDown: 1 } as const)[event.key] : undefined;
        if (!by || locked || (by < 0 ? first : last)) return;
        event.preventDefault();
        onMove(by);
      }}
      className={cn('flex items-start gap-1 rounded-xl border px-1.5 py-1', chosen ? 'border-accent bg-accent/10' : 'border-transparent hover:bg-surface-tertiary', dragged && 'opacity-40', target && 'shadow-[0_-2px_0_var(--color-accent)]')}
    >
      <span className="mt-[7px] cursor-grab text-text-muted" data-tip={t('report.part_drag')}><GripVertical className="size-3.5" aria-hidden /></span>
      {renaming ? (
        <input
          autoFocus
          defaultValue={title}
          aria-label={t('report.part_name')}
          onFocus={(event) => event.target.select()}
          onBlur={(event) => rename(event.target.value)}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) return;
            if (event.key === 'Enter') rename(event.currentTarget.value);
            if (event.key === 'Escape') setRenaming(false);
          }}
          className={cn('h-7 min-w-0 flex-1 rounded-md border border-accent bg-surface-primary px-1.5 text-[13px]', FOCUS)}
        />
      ) : (
        <button type="button" aria-pressed={chosen} data-tip={chosen && !locked ? t('report.part_rename') : undefined} onClick={() => (chosen && !locked ? setRenaming(true) : onChoose())} className={cn('flex min-h-7 min-w-0 flex-1 cursor-pointer items-start gap-2 rounded-lg py-[3px] pl-0.5 text-left text-[13px] leading-[1.45] [overflow-wrap:anywhere]', hidden ? 'text-text-muted line-through decoration-text-muted/60' : chosen && 'font-medium', FOCUS)}>
          <Icon className={cn('mt-[2px] size-3.5 shrink-0', chosen ? 'text-accent' : 'text-text-muted')} aria-hidden />
          <span className="min-w-0">{title}</span>
        </button>
      )}
      {chosen && !renaming && (
        <span className="flex shrink-0">
          <IconButton size="sm" icon={ArrowUp} label={t('report.part_up')} disabled={first || locked} className={small} onClick={() => onMove(-1)} />
          <IconButton size="sm" icon={ArrowDown} label={t('report.part_down')} disabled={last || locked} className={small} onClick={() => onMove(1)} />
        </span>
      )}
      <IconButton size="sm" icon={hidden ? EyeOff : Eye} label={t(hidden ? 'report.part_show' : 'report.part_hide', { name: title })} disabled={locked} className={small} onClick={onHide} />
    </li>
  );
}
