import { Handle, Position, useViewportStore, type NodeProps } from '@xyflow/react';
import { CircleOff, CornerDownRight, Pin, TriangleAlert } from 'lucide-react';
import { memo } from 'react';
import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { ModelLogo } from '../../models/model-logo';
import { useModels } from '../../models/models-context';
import { colourOf, groupOf, iconOf, tellKind, tellKinds } from '../looks';
import { NodeStateIcon } from '../node-state-icon';
import { PictureModel } from '../picture-needs';
import { NodePictures, showsPictures } from './node-pictures';
import { ERROR_PORT, type InPort, type OutPort } from '../ports';
import type { Card } from './cards';
import { DraftBadge, DRAFT_FRAME } from './draft-badge';
import { useEditor, useNodeState } from './editor-context';
import { shownDrawing, shownProblems } from './editor-store';

export const NODE_WIDTH = 228;
/** How much of a text fits into two lines of a node. */
const QUOTE = 60;
const shorten = (text: string) => (text.length > QUOTE ? `${text.slice(0, QUOTE).trimEnd()}…` : text);
/** Below this only the names can be read, so only they are drawn. */
const FAR = 0.5;
/** Whether the canvas is so far away. A store of the library, so that only crossing the border draws anything. */
const useFar = () => useViewportStore((state) => state.transform[2] < FAR);

/** A box on the canvas. memo: the canvas is drawn at every step of a drag, its nodes need not be. */
export const StepNode = memo(function StepNode({ id, selected }: NodeProps) {
  const card = useEditor((state) => shownDrawing(state).cards[id]);
  const problem = useEditor((state) => shownProblems(state).find((one) => one.node === id));
  const pinned = useEditor((state) => state.pinned.includes(id));
  const state = useNodeState(id);
  const mark = useEditor((state) => state.preview?.marks[id]);
  const far = useFar();
  if (!card) return null;
  const { title, icon, group, inputs, outputs, disabled } = card;
  const Icon = iconOf(icon);
  const running = state?.state === 'running';
  const wrong = problem && !problem.warning;
  return (
    <div
      style={{ width: NODE_WIDTH }}
      className={cn(
        'relative rounded-xl border bg-surface-popover shadow-[var(--shadow-1)] dark:bg-surface-tertiary transition-[border-color,box-shadow] duration-150',
        selected && 'ring-2 ring-accent/35',
        mark ? DRAFT_FRAME[mark] : selected ? 'border-accent' : wrong ? 'border-error' : running ? 'border-info' : 'border-border dark:border-text-muted/40',
        disabled && 'border-dashed',
      )}
    >
      {mark && <DraftBadge mark={mark} far={far} />}
      <div className={cn('flex items-center gap-2 px-2.5', far ? 'min-h-12 pb-1 pt-3' : 'pb-1 pt-2.5', disabled && 'opacity-60')}>
        <span className={cn('grid shrink-0 place-items-center rounded-md', far ? 'size-9' : 'size-6', groupOf(group).tile)}><Icon className={far ? 'size-5' : 'size-3.5'} aria-hidden /></span>
        <b className={cn('min-w-0 flex-1 font-semibold', far ? 'line-clamp-3 text-[20px] leading-6 [overflow-wrap:anywhere]' : 'truncate text-[13px]')} title={title}>{title}</b>
        {disabled ? <Mark icon={CircleOff} label={t(disabled === 'off' ? 'flow.node_off' : 'flow.node_bypassed')} /> : pinned && !state ? <Mark icon={Pin} label={t('flow.node_pinned')} /> : state && state.state !== 'waiting' && <NodeStateIcon state={state} small />}
        {problem && <Mark icon={TriangleAlert} label={problem.message_vi} tone={wrong ? 'bg-error/12 text-error' : 'bg-warning/15 text-warning'} />}
      </div>
      {/* The ports stay when the text goes: the wires end at them. */}
      <div className={cn('grid grid-cols-2 gap-x-2 pb-2 pt-1', far && 'pb-1.5 pt-0', disabled && 'opacity-60')}>
        <div className="min-w-0">{inputs.map((port) => <Input key={port.id} port={port} far={far} />)}</div>
        <div className="min-w-0">{outputs.map((port) => <Output key={port.id} port={port} far={far} />)}</div>
      </div>
      {!far && (card.role || card.pictures || card.quote) && (
        <div className={cn('flex flex-col gap-1.5 px-2.5 pb-2.5', disabled && 'opacity-60')}>
          {card.role && <ModelLine card={card} />}
          {card.pictures && <PictureModel need={card.pictures} />}
          {card.quote && <p className="rounded-md bg-surface-tertiary px-2 py-1.5 dark:bg-surface-primary text-[12px] leading-4 text-text-secondary [overflow-wrap:anywhere]" title={card.quote}>{shorten(card.quote)}</p>}
        </div>
      )}
      {!far && !disabled && state && showsPictures(card) && <NodePictures card={card} state={state} />}
    </div>
  );
});

function Mark({ icon: Icon, label, tone = 'bg-surface-tertiary text-text-secondary' }: { icon: typeof Pin; label: string; tone?: string }) {
  return <span role="img" aria-label={label} data-tip={label} className={cn('grid size-[22px] shrink-0 place-items-center rounded-md', tone)}><Icon className="size-3.5" aria-hidden /></span>;
}

/** Round: one thing, square: several, hollow: can stay empty. */
const PORT = '!size-2.5 !min-h-0 !min-w-0 !border-2';
/** Easier to hit. Not from far away, where it would lie over the port beside it. */
const WIDE = 'after:absolute after:-inset-1.5 after:content-[""]';
const ROW = 'relative flex h-[22px] items-center text-[12px] leading-[18px] text-text-secondary';

function Input({ port: { id, title, kinds, optional, list, wired }, far }: { port: Card['inputs'][number]; far: boolean }) {
  const colour = colourOf(kinds.length === 1 ? (kinds[0] ?? '') : 'any');
  return (
    <div className={cn(ROW, 'pl-3', far && '!h-4')}>
      <Handle type="target" position={Position.Left} id={id} aria-label={title} data-tip={tellPort(title, tellKinds(kinds), list)} className={cn(PORT, !far && WIDE, list ? '!rounded-[3px]' : '!rounded-full')} style={{ borderColor: colour, background: optional && !wired ? 'var(--color-surface-popover)' : colour }} />
      {!far && <span className="truncate" title={title}>{title}</span>}
    </div>
  );
}

function Output({ port: { id, title, kind, list }, far }: { port: OutPort; far: boolean }) {
  const failed = id === ERROR_PORT;
  const name = failed ? t('flow.port_error') : title;
  const colour = failed ? 'var(--color-error)' : colourOf(kind);
  return (
    <div className={cn(ROW, 'justify-end pr-3', far && '!h-4')}>
      {!far && <span className="truncate" title={name}>{name}</span>}
      <Handle type="source" position={Position.Right} id={id} aria-label={name} data-tip={tellPort(name, kind ? tellKind(kind) : t('flow.kind_later'), list)} className={cn(PORT, !far && WIDE, list ? '!rounded-[3px]' : '!rounded-full')} style={{ borderColor: colour, background: colour }} />
    </div>
  );
}
const tellPort = (title: InPort['title'], kind: string, list: boolean) => t(list ? 'flow.port_list' : 'flow.port_one', { title, kind });

function ModelLine({ card: { role, model } }: { card: Card }) {
  const found = useModels(({ view }) => (view.status === 'ready' ? view.data.models.find((one) => (model ? one.id === model : one.used_for.includes(role))) : undefined));
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-[12px] text-text-secondary">
      {found ? <ModelLogo family={found.family} size="xs" /> : <CornerDownRight className="size-3.5 shrink-0" aria-hidden />}
      <span className="truncate" title={found?.name}>{found?.name ?? t(model ? 'flow.model_gone' : 'flow.model_none')}</span>
    </span>
  );
}
