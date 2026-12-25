import type { Manifest } from '../../api/localai/internal/flow';

/** The file format of internal/flow/format.go. The binding generator only knows it as "any". Keys not named here are kept as they are. */
export type Params = Record<string, unknown>;
export type RunPolicy = { retry: number; pause_s?: number; timeout_s?: number; on_error?: string; value?: Params; always?: boolean };
export type GraphNode = { id: string; type: string; title?: string; params?: Params; pos: [number, number]; disabled?: string; run?: RunPolicy };
export type Group = { title: string; nodes: string[]; color?: string };
export type Note = { text: string; pos: [number, number]; color?: string };
export type Graph = { format: number; id: string; rev: number; name: string; about?: string; icon?: string; nodes: GraphNode[]; edges: string[]; groups?: Group[]; notes?: Note[] };

/** A wire, which the file writes as "from.out>to.in". */
export type Wire = { from: string; out: string; to: string; in: string };
export type Manifests = Record<string, Manifest>;

export const MAX_NODES = 500;
export const MAX_NAME = 200;

/** Go has checked the file already; it only sends null where a list is empty. */
export function readGraph(raw: Graph): Graph {
  return { ...raw, nodes: raw.nodes ?? [], edges: raw.edges ?? [] };
}

export function readWire(edge: string): Wire {
  const [from = '', to = ''] = edge.split('>');
  const cut = (end: string): [string, string] => [end.slice(0, end.indexOf('.')), end.slice(end.indexOf('.') + 1)];
  const [source, out] = cut(from);
  const [target, into] = cut(to);
  return { from: source, out, to: target, in: into };
}
export const writeWire = (wire: Wire) => `${wire.from}.${wire.out}>${wire.to}.${wire.in}`;

export const kindOfNode = (type: string) => type.split('@')[0] ?? '';
export const byKind = (list: Manifest[]): Manifests => Object.fromEntries(list.map((one) => [one.type, one]));
export const manifestOf = (node: GraphNode, manifests: Manifests): Manifest | undefined => manifests[kindOfNode(node.type)];
/** The name a person gave the node, or that of its kind. */
export const titleOf = (node: GraphNode, manifests: Manifests) => node.title || manifestOf(node, manifests)?.title_vi || kindOfNode(node.type);

export const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value);
