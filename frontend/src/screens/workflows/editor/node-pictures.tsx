import { useCallback, type ReactNode } from 'react';
import { WorkflowService } from '../../../api/localai/internal/api';
import type { NodeState, Value } from '../../../api/localai/internal/flow';
import { FileThumb } from '../../../components/file-thumb';
import { unwrap } from '../../../lib/call';
import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { useCall } from '../../../lib/use-call';
import { LivePicture } from '../../fashion/live-picture';
import { tellWork, useWorkOf } from '../live-work';
import { ClipThumb } from '../picture-tile';
import { hasOutput } from '../run-look';
import { filesOf } from '../value-parts';
import type { Card } from './cards';
import { useEditor } from './editor-context';

/** As many as fit side by side; the one in work is always among them. */
const MOST = 3;

/** Nodes that take or make pictures. Those that only pass them on would show the same ones again. */
export const showsPictures = ({ pictures, icon, outputs }: Card) => !!pictures || (['image', 'images'].includes(icon) && outputs.some(({ kind }) => kind === 'image'));

/** What a node took or made in the run on screen, small, and below it how far it is. */
export function NodePictures({ card, state }: { card: Card; state: NodeState }) {
  const run = useEditor((all) => all.run) ?? '';
  const now = useWorkOf(run, card.id);
  const clip = card.group === 'vid';
  const some = hasOutput(state.state) || (state.state === 'running' && state.done > 0);
  const made = useMade(run, card.id, some ? `${state.state}:${state.done}` : '');
  const shown = made.slice(now ? 1 - MOST : -MOST);
  const foot = now ? tellWork(now, state, card.pictures, clip) : made.length > 0 && card.pictures ? t(clip ? 'flow.made_clips' : 'flow.made_pictures', { n: String(made.length) }) : '';
  if (shown.length === 0 && !now) return null;
  return (
    <>
      <div className="mx-2.5 mb-2.5 flex justify-center gap-1.5 rounded-lg bg-surface-tertiary p-1.5 dark:bg-surface-primary">
        {shown.map((file, i) => <Small key={file.id} more={i === 0 ? made.length - shown.length : 0}>{clip ? <ClipThumb file={file} /> : <FileThumb file={file} large />}</Small>)}
        {now && <Small live><LivePicture id={now.id} small work={clip ? 'film' : 'draw'} /></Small>}
      </div>
      {foot && <p className="truncate border-t border-border px-2.5 py-1.5 text-[12px] leading-4 tabular-nums text-text-secondary" title={foot}>{foot}</p>}
    </>
  );
}

/** One size for all, in the middle of the node, however many there are. more: the ones before it that have no place here. */
const Small = ({ live = false, more = 0, children }: { live?: boolean; more?: number; children: ReactNode }) => (
  <span className={cn('relative grid h-20 w-[60px] shrink-0 place-items-center overflow-hidden rounded-md bg-surface-popover shadow-[var(--shadow-1)]', live && 'ring-2 ring-info')}>
    {children}
    {more > 0 && <span className="absolute left-1 top-1 rounded bg-black/65 px-1 text-[12px] font-semibold leading-4 text-white">+{more}</span>}
  </span>
);

/** version: another one means that there is more to see; empty means nothing yet. */
function useMade(run: string, node: string, version: string) {
  const { state } = useCall(useCallback(async () => (version ? Object.values(await unwrap<{ [_ in string]?: Value }>(WorkflowService.Outputs(run, node), {})).flatMap((value) => (value ? filesOf(value) : [])) : []), [run, node, version]));
  return state.status === 'ready' ? state.data : [];
}
