import type { Manifest } from '../../../api/localai/internal/flow';
import { t } from '../../../lib/translate';
import { manifestOf, type Graph, type Manifests, type Wire } from '../graph';
import { tellKind, tellKinds } from '../looks';
import { inputsOf, Outputs } from '../ports';
import { portFor, refusalOf, withWire, type Refusal } from '../wiring';
import { addNode } from './edit-graph';

/** The loose end of a wire: something that comes out of a node, or a port that wants something. */
export type LooseEnd = { node: string; port: string; side: 'out' | 'in' };

/** What a loose end is about: the kind that comes, or the kinds that are taken. */
export function kindsAt(graph: Graph, manifests: Manifests, end: LooseEnd, plugs: Record<string, string[]>): string[] {
  const outputs = new Outputs(graph, manifests);
  if (end.side === 'out') return [outputs.of(end.node).find(({ id }) => id === end.port)?.kind ?? ''].filter(Boolean);
  const node = graph.nodes.find(({ id }) => id === end.node);
  const manifest = node && manifestOf(node, manifests);
  return (manifest && inputsOf(node, manifest, outputs.wiresInto(end.node).map((wire) => wire.in), plugs[end.node]).find(({ id }) => id === end.port)?.kinds) ?? [];
}

/** The kinds of nodes that can go on from a loose end. */
export function nodesFor(manifests: Manifests, side: LooseEnd['side'], kinds: string[]): Manifests {
  const any = kinds.length === 0 || kinds.includes('any');
  const suits = ({ inputs, outputs }: Manifest) =>
    side === 'out' ? (inputs ?? []).some((port) => any || port.kinds.some((kind) => kind === 'any' || kinds.includes(kind))) : (outputs ?? []).some((out) => any || !out.kind || kinds.includes(out.kind));
  return Object.fromEntries(Object.entries(manifests).filter(([, one]) => suits(one)));
}

/** Connects a wire that fits. Answers why when it does not. */
export function connect(graph: Graph, manifests: Manifests, wire: Wire, plugs: Record<string, string[]>): { graph: Graph } | { refusal: Refusal } {
  const refusal = refusalOf(graph, manifests, wire, plugs[wire.to]);
  if (refusal) return { refusal };
  const target = graph.nodes.find(({ id }) => id === wire.to);
  const several = !!(target && manifestOf(target, manifests)?.inputs?.find(({ id }) => id === wire.in)?.list);
  return { graph: withWire(graph, wire, several) };
}

/** The wire that ties a loose end to a node, at the first port that fits. */
export function wireTo(graph: Graph, manifests: Manifests, end: LooseEnd, to: string): Wire | null {
  const node = graph.nodes.find(({ id }) => id === to);
  const manifest = node && manifestOf(node, manifests);
  if (!manifest) return null;
  const outputs = new Outputs(graph, manifests);
  if (end.side === 'in') {
    const wires = outputs.of(to).map((out): Wire => ({ from: to, out: out.id, to: end.node, in: end.port }));
    return wires.find((wire) => !refusalOf(graph, manifests, wire, [end.port])) ?? null;
  }
  const kind = outputs.of(end.node).find(({ id }) => id === end.port)?.kind ?? '';
  const wired = outputs.wiresInto(to).map((wire) => wire.in);
  const free = inputsOf(node, manifest, wired).filter(({ id }) => !wired.includes(id));
  const port = portFor(free, kind);
  return port ? { from: end.node, out: end.port, to, in: port.id } : null;
}

/** Puts a new node in, tied to a loose end when there is one. Null when the graph is full. */
export function addTied(graph: Graph, manifests: Manifests, manifest: Manifest, pos: [number, number], end: LooseEnd | null): { graph: Graph; id: string } | null {
  const added = addNode(graph, manifest, pos);
  const wire = added && end && wireTo(added.graph, manifests, end, added.id);
  const tied = wire && connect(added.graph, manifests, wire, { [wire.to]: [wire.in] });
  return tied && 'graph' in tied ? { id: added.id, graph: tied.graph } : added;
}

export function tellRefusal(refusal: Refusal): string {
  switch (refusal.reason) {
    case 'kind':
      return t('flow.no_kind', { want: tellKinds(refusal.want).toLowerCase(), got: tellKind(refusal.got).toLowerCase() });
    case 'mixed':
      return t('flow.no_mixed');
    case 'loop':
      return t('flow.no_loop');
    case 'twice':
      return t('flow.no_twice');
    case 'same_node':
      return t('flow.no_self');
    case 'no_port':
      return t('flow.no_port');
  }
}
