import type { ResultNode } from '../../api/localai/internal/api';
import { manifestOf, readWire, type Graph, type GraphNode, type Manifests } from './graph';

/** The nodes in the order of the work; the ones of a loop stand at the end. */
export function inOrder(graph: Graph): GraphNode[] {
  const wires = graph.edges.map(readWire);
  const left = new Map(graph.nodes.map(({ id }) => [id, new Set(wires.filter(({ to }) => to === id).map(({ from }) => from))]));
  const order: GraphNode[] = [];
  let rest = graph.nodes;
  while (rest.length > 0) {
    const ready = rest.filter(({ id }) => left.get(id)?.size === 0);
    if (ready.length === 0) return [...order, ...rest];
    order.push(...ready);
    const done = new Set(ready.map(({ id }) => id));
    rest = rest.filter(({ id }) => !done.has(id));
    for (const { id } of rest) for (const from of done) left.get(id)?.delete(from);
  }
  return order;
}

/** What a run is for, as in internal/flow: one node, the results, or the ends of a graph without any. */
export function goalsOf(graph: Graph, manifests: Manifests, results: ResultNode[], until: string | undefined): string[] {
  if (until) return [until];
  if (results.length > 0) return results.map(({ node }) => node);
  const used = new Set(graph.edges.map((edge) => readWire(edge).from));
  return graph.nodes.filter((node) => !used.has(node.id) && !manifestOf(node, manifests)?.can.form).map(({ id }) => id);
}

export type Source = { node: string; out: string; title: string };

/** What a written file was made of. Go cannot open a file for the page, but the text and the tables that went into it are there. */
export function sourcesOfFile(graph: Graph, manifests: Manifests, result: string): Source[] {
  const wires = graph.edges.map(readWire);
  const own = graph.nodes.find(({ id }) => id === result);
  const maker = own && manifestOf(own, manifests)?.can.result ? wires.find(({ to }) => to === result)?.from : result;
  const node = graph.nodes.find(({ id }) => id === maker);
  const inputs = node ? (manifestOf(node, manifests)?.inputs ?? []) : [];
  return wires.flatMap((wire) => {
    const port = wire.to === maker ? inputs.find(({ id, repeat }) => id === wire.in || (repeat && wire.in.startsWith(`${id}_`))) : undefined;
    return port && !port.kinds.some((kind) => kind === 'file') ? [{ node: wire.from, out: wire.out, title: port.title_vi }] : [];
  });
}
