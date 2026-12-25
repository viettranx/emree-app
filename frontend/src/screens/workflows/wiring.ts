import { manifestOf, readWire, writeWire, type Graph, type Manifests, type Wire } from './graph';
import { inputsOf, Outputs, type InPort } from './ports';

/** Why a wire cannot go there. */
export type Refusal = { reason: 'same_node' | 'loop' | 'twice' | 'no_port' } | { reason: 'kind'; want: string[]; got: string } | { reason: 'mixed' };

const fits = (port: InPort, kind: string) => !kind || port.kinds.includes('any') || port.kinds.includes(kind);

/** Whether something of this kind could go into a node at all, and where first. */
export const portFor = (ports: InPort[], kind: string) => ports.find((port) => fits(port, kind));

/** Whether the work of one node goes, over any number of wires, into another. */
export function leadsTo(graph: Graph, from: string, to: string): boolean {
  const next = new Map<string, string[]>();
  for (const edge of graph.edges) {
    const wire = readWire(edge);
    next.set(wire.from, [...(next.get(wire.from) ?? []), wire.to]);
  }
  const seen = new Set<string>();
  const open = [from];
  for (let now = open.pop(); now !== undefined; now = open.pop()) {
    if (now === to) return true;
    if (seen.has(now)) continue;
    seen.add(now);
    open.push(...(next.get(now) ?? []));
  }
  return false;
}

/** Looks at a wire before it is made. Null when it fits. Go checks everything once more. */
export function refusalOf(graph: Graph, manifests: Manifests, wire: Wire, plugs: readonly string[] = []): Refusal | null {
  const target = graph.nodes.find((node) => node.id === wire.to);
  const manifest = target && manifestOf(target, manifests);
  if (wire.from === wire.to) return { reason: 'same_node' };
  if (!target || !manifest) return { reason: 'no_port' };
  if (graph.edges.includes(writeWire(wire))) return { reason: 'twice' };
  const outputs = new Outputs(graph, manifests);
  const into = outputs.wiresInto(wire.to);
  const port = inputsOf(target, manifest, into.map((one) => one.in), plugs).find((one) => one.id === wire.in);
  const out = outputs.of(wire.from).find((one) => one.id === wire.out);
  if (!port || !out) return { reason: 'no_port' };
  if (!fits(port, out.kind)) return { reason: 'kind', want: port.kinds, got: out.kind };
  // Things that are gathered must be of one kind.
  const stem = /^(.+)_\d+$/.exec(wire.in)?.[1];
  const others = into.filter((one) => (port.list ? one.in === wire.in : port.source === 'port' && stem !== undefined && one.in !== wire.in && one.in.startsWith(`${stem}_`)));
  const kinds = others.map((one) => outputs.of(one.from).find(({ id }) => id === one.out)?.kind).filter(Boolean);
  if (out.kind && kinds.some((kind) => kind !== out.kind)) return { reason: 'mixed' };
  if (leadsTo(graph, wire.to, wire.from)) return { reason: 'loop' };
  return null;
}

/** Puts a wire in. A port for one thing lets go of what it had. */
export function withWire(graph: Graph, wire: Wire, several: boolean): Graph {
  const kept = several ? graph.edges : graph.edges.filter((edge) => {
    const other = readWire(edge);
    return other.to !== wire.to || other.in !== wire.in;
  });
  return { ...graph, edges: [...kept, writeWire(wire)] };
}
