import { Braces, CalendarDays, Hash, SquareDashed } from 'lucide-react';
import type { Setting } from '../../../api/localai/internal/flow';
import { t } from '../../../lib/translate';
import { isRecord, manifestOf, type GraphNode } from '../graph';
import { iconOf } from '../looks';
import { Outputs, VARIABLE_KINDS } from '../ports';
import { leadsTo } from '../wiring';
import { valueOf, variablesOf } from '../setting-values';
import { connect } from './connect';
import type { EditorStore } from './editor-store';
import type { Insert } from './prompt-field';

const MOST = 12;

/** A name for a new variable that the node does not have yet. */
function freeVariable(taken: string[]): string {
  let n = 1;
  while (taken.includes(`v_${n}`)) n++;
  return `v_${n}`;
}

/** What can be put into a text of this node: what other nodes give, the parts of the record it gets, and what the app knows. */
export function insertsFor(store: EditorStore, node: GraphNode, step: string): Insert[] {
  const { graph, manifests } = store;
  const manifest = manifestOf(node, manifests);
  if (!manifest) return [];
  const outputs = new Outputs(graph, manifests);
  const taken = variablesOf(node, manifest).map(({ id }) => id);
  const id = freeVariable(taken);
  const tie = (from: string, out: string) => () =>
    store.edit((now) => {
      const next = connect(now, manifests, { from, out, to: node.id, in: id }, store.state.plugs);
      return 'graph' in next ? next.graph : now;
    }, step);
  const near = [...graph.nodes].sort((a, b) => Math.hypot(a.pos[0] - node.pos[0], a.pos[1] - node.pos[1]) - Math.hypot(b.pos[0] - node.pos[0], b.pos[1] - node.pos[1]));
  const given = near.flatMap((other): Insert[] => {
    const card = store.state.drawing.cards[other.id];
    if (!card || other.id === node.id || leadsTo(graph, node.id, other.id)) return [];
    return outputs.of(other.id).filter(({ kind }) => VARIABLE_KINDS.includes(kind)).map((out) => ({
      label: card.outputs.length > 1 ? `${card.title} · ${out.title}` : card.title,
      icon: iconOf(card.icon),
      piece: { var: id, label: card.title },
      then: tie(other.id, out.id),
    }));
  }).slice(0, MOST);
  const record = (manifest.inputs ?? []).find((port) => port.kinds.some((kind) => kind === 'json'));
  const parts = record ? [...partsOf(store, outputs.wiresInto(node.id).find((wire) => wire.in === record.id)?.from), ''] : [];
  return [
    ...given,
    ...parts.map((field, i): Insert => ({ label: field ? t('flow.part', { name: field }) : t('flow.part_other'), icon: Braces, piece: { field: field || t('flow.part_new') }, separated: i === 0 })),
    { label: t('flow.auto_date'), icon: CalendarDays, piece: { auto: 'date' }, separated: true },
    { label: t('flow.auto_month'), icon: CalendarDays, piece: { auto: 'month' } },
    { label: t('flow.auto_index'), icon: Hash, piece: { auto: 'index' } },
    { label: t('flow.gap_new'), icon: SquareDashed, piece: { var: id, label: t('flow.gap_name', { n: String(taken.length + 1) }) }, separated: true },
  ];
}

/** The names of the parts a node gives, when it says which ones it takes out. */
function partsOf(store: EditorStore, source: string | undefined): string[] {
  const node = store.graph.nodes.find(({ id }) => id === source);
  const setting: Setting | undefined = node && manifestOf(node, store.manifests)?.settings?.find(({ control }) => control === 'shape');
  const value = node && setting && valueOf(setting, node.params);
  return Array.isArray(value) ? value.filter(isRecord).flatMap(({ title }) => (typeof title === 'string' && title ? [title] : [])) : [];
}
