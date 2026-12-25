import type { Node, NodeProps } from '@xyflow/react';
import { X } from 'lucide-react';
import { memo } from 'react';
import { IconButton } from '../../../components/icon-button';
import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { editNote } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { isFixed, shownGraph } from './editor-store';

export type NoteData = Node<{ index: number }, 'note'>;

/** Words beside the nodes, for people only. */
export const NoteNode = memo(function NoteNode({ data: { index }, selected }: NodeProps<NoteData>) {
  const store = useEditorStore();
  const text = useEditor((state) => shownGraph(state).notes?.[index]?.text) ?? '';
  const fixed = useEditor(isFixed);
  return (
    <div className={cn('w-[220px] rounded-xl border bg-[color-mix(in_oklab,var(--color-warning)_14%,var(--color-surface-popover))] p-1.5 pt-0 shadow-[var(--shadow-1)]', selected ? 'border-accent ring-2 ring-accent/35' : 'border-warning/40')}>
      <div className="flex h-8 cursor-grab items-center justify-between pl-1.5 text-[12px] font-medium text-text-secondary">
        {t('flow.note')}
        {!fixed && <IconButton size="sm" icon={X} label={t('flow.note_remove')} className="nodrag !size-7" onClick={() => store.edit((graph) => editNote(graph, index, () => null))} />}
      </div>
      <textarea
        value={text}
        readOnly={fixed}
        rows={Math.min(12, Math.max(2, text.split('\n').length + Math.floor(text.length / 30)))}
        aria-label={t('flow.note')}
        placeholder={t('flow.note_hint')}
        onChange={(event) => store.edit((graph) => editNote(graph, index, (note) => ({ ...note, text: event.target.value })), `note:${index}`)}
        className="nodrag nowheel block w-full resize-none rounded-lg bg-transparent px-1.5 pb-1 text-[13px] leading-5 outline-none placeholder:text-text-muted focus-visible:ring-1 focus-visible:ring-accent"
      />
    </div>
  );
});
