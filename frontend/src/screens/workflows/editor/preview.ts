import type { Problem } from '../../../api/localai/internal/flow';
import type { Change, Difference } from '../../../api/localai/internal/flow/assist';
import type { Graph, Manifests } from '../graph';
import { draw, type Drawing } from './cards';

/** What a draft does with a node. */
export type Mark = 'add' | 'change' | 'remove';
export type Preview = {
  /** The draft, and the nodes and wires it takes away at their old places. */
  graph: Graph;
  drawing: Drawing;
  problems: Problem[];
  marks: Record<string, Mark>;
  wires: Record<string, 'add' | 'remove'>;
};

/** Draws a draft over the workflow it comes from. */
export function previewOf(before: Graph, draft: Graph, changes: readonly Change[], problems: Problem[], manifests: Manifests): Preview {
  const stays = new Set(draft.nodes.map(({ id }) => id));
  const was = new Set(before.nodes.map(({ id }) => id));
  const gone = before.nodes.filter(({ id }) => !stays.has(id));
  const past = draw(before, manifests, {});
  const next = draw(draft, manifests, {});
  const cards = { ...next.cards };
  for (const { id } of gone) if (past.cards[id]) cards[id] = past.cards[id];

  // A wire that is taken away can only be drawn while both of its ports are there.
  const cut = past.wires.filter(({ id, source, sourceHandle, target, targetHandle }) => !draft.edges.includes(id) && cards[source]?.outputs.some((port) => port.id === sourceHandle) && cards[target]?.inputs.some((port) => port.id === targetHandle));
  const marks: Record<string, Mark> = {};
  for (const { kind, node } of changes) if (kind === 'change' && stays.has(node)) marks[node] = 'change';
  for (const id of stays) if (!was.has(id)) marks[id] = 'add';
  for (const { id } of gone) marks[id] = 'remove';
  const wires: Preview['wires'] = {};
  for (const id of draft.edges) if (!before.edges.includes(id)) wires[id] = 'add';
  for (const { id } of cut) wires[id] = 'remove';
  return {
    graph: { ...draft, nodes: [...draft.nodes, ...gone], edges: [...draft.edges, ...cut.map(({ id }) => id)] },
    drawing: { cards, wires: [...next.wires, ...cut] },
    problems, marks, wires,
  };
}

const same = ({ before, after }: Difference) => JSON.stringify(before ?? null) === JSON.stringify(after ?? null);

function joinSettings(first: Difference[], then: Difference[]): Difference[] {
  // The name of a node is called "title", and so are some settings.
  const key = ({ setting, title_vi }: Difference) => `${setting}:${title_vi}`;
  const all = new Map(first.map((one) => [key(one), one]));
  for (const one of then) all.set(key(one), { ...one, before: all.has(key(one)) ? all.get(key(one))?.before : one.before });
  return [...all.values()].filter((one) => !same(one));
}

/** The changes of a draft that was made from another draft, as seen from the workflow itself. */
export function joinChanges(first: readonly Change[], then: readonly Change[]): Change[] {
  const all = new Map(first.map((one) => [one.node, one]));
  for (const next of then) {
    const had = all.get(next.node);
    if (had?.kind === 'add' && next.kind === 'remove') all.delete(next.node);
    else if (!had || next.kind === 'remove') all.set(next.node, next);
    else {
      const joined = { ...next, kind: had.kind === 'remove' ? 'change' : had.kind, wired: had.wired || next.wired, settings: joinSettings(had.settings, next.settings) };
      if (joined.kind === 'change' && !joined.wired && joined.settings.length === 0) all.delete(next.node);
      else all.set(next.node, joined);
    }
  }
  return [...all.values()];
}
