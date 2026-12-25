import { X } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../../components/button';
import { IconButton } from '../../../components/icon-button';
import { cn } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { colourOf, tellKind, tellKinds } from '../looks';
import { hasOutput } from '../run-look';
import { useWorkflows } from '../workflows-context';
import type { Card, WireLook } from './cards';
import { connect } from './connect';
import { removeWires } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { SourceMenu } from './source-menu';
import { Outputs } from '../result-card';

/** What goes into a node, port by port, with the node it comes from. Everything a wire can do can be done here with the keyboard. */
export function InputTab({ card }: { card: Card }) {
  const wires = useEditor((state) => state.drawing.wires);
  if (card.inputs.length === 0) return <p className="text-[13px] text-text-secondary">{t('flow.no_inputs')}</p>;
  return <div className="flex flex-col gap-2.5">{card.inputs.map((port) => <Port key={port.id} node={card.id} port={port} wires={wires.filter((wire) => wire.target === card.id && wire.targetHandle === port.id)} />)}</div>;
}

function Port({ node, port, wires }: { node: string; port: Card['inputs'][number]; wires: WireLook[] }) {
  const store = useEditorStore();
  const readOnly = useEditor((state) => state.readOnly);
  const { id, title, kinds, optional, list } = port;
  const got = wires[0]?.kind;
  const tie = (from: string, out: string) =>
    store.edit((graph) => {
      const next = connect(graph, store.manifests, { from, out, to: node, in: id }, store.state.plugs);
      return 'graph' in next ? next.graph : graph;
    });
  return (
    <section aria-label={title} className="rounded-xl border border-border bg-surface-primary px-3 py-2.5 dark:bg-surface-secondary">
      <div className="flex items-center gap-2">
        <span className={cn('size-2.5 shrink-0', list ? 'rounded-[3px]' : 'rounded-full')} style={{ background: colourOf(got ?? (kinds.length === 1 ? (kinds[0] ?? '') : 'any')) }} aria-hidden />
        <b className="min-w-0 flex-1 text-[13.5px] font-semibold [overflow-wrap:anywhere]">{title}</b>
        <span className="max-w-[45%] text-right text-caption text-text-muted">{got ? tellKind(got) : tellKinds(kinds)}</span>
      </div>
      {wires.map((wire) => <Source key={wire.id} wire={wire} readOnly={readOnly} />)}
      {wires.length === 0 && <p className={cn('mt-1 text-caption', optional ? 'text-text-muted' : 'text-warning-text')}>{t(optional ? 'flow.may_be_empty' : 'flow.not_wired')}</p>}
      {!readOnly && (wires.length === 0 || list) && <SourceMenu node={node} port={id} onPick={tie} />}
    </section>
  );
}

/** Where the value comes from, and what it was in the run that is shown. */
function Source({ wire: { id, source, sourceHandle }, readOnly }: { wire: WireLook; readOnly: boolean }) {
  const store = useEditorStore();
  const [open, setOpen] = useState(false);
  const from = useEditor((state) => state.drawing.cards[source]);
  const run = useEditor((state) => state.run);
  const ran = useWorkflows((state) => (run ? hasOutput(state.views[run]?.nodes.find((one) => one.node === source)?.state) : false));
  if (!from) return null;
  const out = from.outputs.length > 1 ? from.outputs.find((one) => one.id === sourceHandle)?.title : '';
  return (
    <div className="mt-1">
      <div className="flex items-center gap-1">
        <button type="button" onClick={() => store.select([source])} className="min-w-0 flex-1 cursor-pointer rounded text-left text-caption text-text-secondary underline-offset-2 hover:underline [overflow-wrap:anywhere]">{t('flow.from_node', { name: out ? `${from.title} · ${out}` : from.title })}</button>
        {!readOnly && <IconButton size="sm" icon={X} label={t('flow.wire_remove')} onClick={() => store.edit((graph) => removeWires(graph, new Set([id])))} />}
      </div>
      {run && ran && <Button size="sm" variant="ghost" aria-expanded={open} className="-ml-2" onClick={() => setOpen(!open)}>{t(open ? 'flow.hide_value' : 'flow.see_value')}</Button>}
      {run && ran && open && <div className="mt-1.5 max-h-80 overflow-y-auto rounded-lg border border-border p-2.5"><Outputs run={run} node={source} only={sourceHandle} /></div>}
    </div>
  );
}
