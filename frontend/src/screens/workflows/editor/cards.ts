import type { Manifest } from '../../../api/localai/internal/flow';
import { manifestOf, readWire, titleOf, type Graph, type GraphNode, type Manifests } from '../graph';
import { inputsOf, Outputs, type InPort, type OutPort } from '../ports';
import { tellSegments, valueOf } from '../setting-values';

/** Everything the canvas shows of a node. Two cards with the same content are the same object, so only nodes that changed are drawn again. */
export type Card = {
  id: string;
  title: string;
  icon: string;
  group: string;
  inputs: (InPort & { wired: boolean })[];
  outputs: OutPort[];
  /** The beginning of the text in it, such as what a model is told. */
  quote: string;
  /** The kind of model it needs, and the one that was chosen for it. */
  role: string;
  model: string;
  /** The kind of models for pictures it needs. */
  pictures: string;
  disabled: string;
  /** Go lists no such node. */
  unknown: boolean;
};
export type WireLook = { id: string; source: string; sourceHandle: string; target: string; targetHandle: string; kind: string; list: boolean };
export type Drawing = { cards: Record<string, Card>; wires: WireLook[] };

const MOST_QUOTE = 90;

function quoteOf(node: GraphNode, manifest: Manifest): string {
  for (const setting of manifest.settings ?? []) {
    if (!['prompt', 'textarea'].includes(setting.control) || setting.advanced) continue;
    const text = tellSegments(valueOf(setting, node.params)).replace(/\s+/g, ' ').trim();
    if (text) return text.length > MOST_QUOTE ? `${text.slice(0, MOST_QUOTE)}…` : text;
  }
  return '';
}

export function draw(graph: Graph, manifests: Manifests, plugs: Record<string, string[]>, before?: Drawing): Drawing {
  const outputs = new Outputs(graph, manifests);
  const same = <T,>(old: T | undefined, next: T): T => (old && JSON.stringify(old) === JSON.stringify(next) ? old : next);
  const cards: Record<string, Card> = {};
  const edges = graph.edges.map(readWire);
  for (const node of graph.nodes) {
    const manifest = manifestOf(node, manifests);
    const wired = outputs.wiresInto(node.id).map((wire) => wire.in);
    const role = manifest?.can.role ?? '';
    const ports = manifest ? inputsOf(node, manifest, wired, plugs[node.id]) : [...new Set(wired)].map((id): InPort => ({ id, title: id, kinds: ['any'], optional: true, list: false, whole: false, source: 'port' }));
    const given = manifest ? outputs.of(node.id) : [...new Set(edges.filter(({ from }) => from === node.id).map(({ out }) => out))].map((id) => ({ id, title: id, kind: '', list: false }));
    const model = role && node.params?.model;
    cards[node.id] = same(before?.cards[node.id], {
      id: node.id,
      title: titleOf(node, manifests),
      icon: manifest?.icon ?? '',
      group: manifest?.group ?? '',
      inputs: ports.map((port) => ({ ...port, wired: wired.includes(port.id) })),
      outputs: given,
      quote: manifest ? quoteOf(node, manifest) : '',
      role,
      model: typeof model === 'string' ? model : '',
      pictures: manifest?.can.pictures ?? '',
      disabled: node.disabled ?? '',
      unknown: !manifest,
    });
  }
  const old = new Map(before?.wires.map((wire) => [wire.id, wire]));
  const wires = graph.edges.map((id): WireLook => {
    const { from, out, to, in: into } = readWire(id);
    const source = cards[from]?.outputs.find((one) => one.id === out);
    return same(old.get(id), { id, source: from, sourceHandle: out, target: to, targetHandle: into, kind: source?.kind ?? '', list: source?.list ?? false });
  });
  return { cards, wires };
}
