import type { Manifest } from '../../../api/localai/internal/flow';
import { kindOfNode, MAX_NODES, readWire, writeWire, type Graph, type GraphNode, type Group, type Manifests, type Note, type Params, type RunPolicy } from '../graph';

/** What Go uses for a node without a "run" part. */
export const USUAL_RUN: RunPolicy = { retry: 1 };

const replace = (graph: Graph, id: string, edit: (node: GraphNode) => GraphNode): Graph => ({ ...graph, nodes: graph.nodes.map((node) => (node.id === id ? edit(node) : node)) });

/** A short name that nothing in the graph has yet, such as "ask_2". */
export function freeId(graph: Graph, type: string): string {
  const stem = kindOfNode(type).split('.').at(-1) || 'node';
  const taken = new Set(graph.nodes.map((node) => node.id));
  let n = 1;
  while (taken.has(`${stem}_${n}`)) n++;
  return `${stem}_${n}`;
}

export function addNode(graph: Graph, manifest: Manifest, pos: [number, number]): { graph: Graph; id: string } | null {
  if (graph.nodes.length >= MAX_NODES) return null;
  const type = `${manifest.type}@${manifest.version}`;
  const id = freeId(graph, type);
  return { id, graph: { ...graph, nodes: [...graph.nodes, { id, type, pos }] } };
}

export function removeNodes(graph: Graph, ids: ReadonlySet<string>): Graph {
  if (!graph.nodes.some((node) => ids.has(node.id))) return graph;
  const groups = graph.groups?.map((group) => ({ ...group, nodes: group.nodes.filter((id) => !ids.has(id)) })).filter((group) => group.nodes.length > 0);
  return {
    ...graph,
    nodes: graph.nodes.filter((node) => !ids.has(node.id)),
    edges: graph.edges.filter((edge) => {
      const { from, to } = readWire(edge);
      return !ids.has(from) && !ids.has(to);
    }),
    ...(groups && { groups }),
  };
}

export const removeWires = (graph: Graph, gone: ReadonlySet<string>): Graph => ({ ...graph, edges: graph.edges.filter((edge) => !gone.has(edge)) });

/** Copies nodes with the wires between them and the ones into them, a little to the side. */
export function duplicate(graph: Graph, ids: readonly string[]): { graph: Graph; ids: string[] } | null {
  if (graph.nodes.length + ids.length > MAX_NODES) return null;
  let next = graph;
  const names = new Map<string, string>();
  for (const node of graph.nodes.filter(({ id }) => ids.includes(id))) {
    const id = freeId(next, node.type);
    names.set(node.id, id);
    next = { ...next, nodes: [...next.nodes, { ...structuredClone(node), id, pos: [node.pos[0] + 40, node.pos[1] + 40] }] };
  }
  const copies = graph.edges.map(readWire).filter(({ to }) => names.has(to)).map((wire) => writeWire({ ...wire, from: names.get(wire.from) ?? wire.from, to: names.get(wire.to) ?? wire.to }));
  return { graph: { ...next, edges: [...next.edges, ...copies] }, ids: [...names.values()] };
}

export function moveNodes(graph: Graph, places: ReadonlyMap<string, [number, number]>): Graph {
  const moved = ({ id, pos }: GraphNode) => {
    const to = places.get(id);
    return !!to && (to[0] !== pos[0] || to[1] !== pos[1]);
  };
  if (!graph.nodes.some(moved)) return graph;
  return { ...graph, nodes: graph.nodes.map((node) => (moved(node) ? { ...node, pos: places.get(node.id) ?? node.pos } : node)) };
}

/** Sets a key, or takes it away when there is nothing to say. */
function withKey<Key extends 'title' | 'params' | 'disabled' | 'run'>(node: GraphNode, key: Key, value: GraphNode[Key]): GraphNode {
  const next = { ...node, [key]: value };
  if (value === undefined) delete next[key];
  return next;
}

export const setTitle = (graph: Graph, id: string, title: string) => replace(graph, id, (node) => withKey(node, 'title', title.trim() ? title : undefined));
/** Takes the wires into ports away that the new settings no longer have. */
export function setParams(graph: Graph, id: string, params: Params, manifests: Manifests, portsOf: (node: GraphNode, manifest: Manifest, wired: string[]) => { id: string }[]): Graph {
  const next = replace(graph, id, (node) => withKey(node, 'params', Object.keys(params).length ? params : undefined));
  const node = next.nodes.find((one) => one.id === id);
  const manifest = node && manifests[kindOfNode(node.type)];
  if (!manifest) return next;
  const wired = next.edges.map(readWire).filter(({ to }) => to === id).map((wire) => wire.in);
  const ports = new Set(portsOf(node, manifest, wired).map((port) => port.id));
  return { ...next, edges: next.edges.filter((edge) => ((wire) => wire.to !== id || ports.has(wire.in))(readWire(edge))) };
}
export const setDisabled = (graph: Graph, id: string, disabled: 'bypass' | 'off' | undefined) => replace(graph, id, (node) => withKey(node, 'disabled', disabled));

export function setRun(graph: Graph, id: string, run: RunPolicy): Graph {
  const plain = JSON.stringify(run) === JSON.stringify(USUAL_RUN);
  const next = replace(graph, id, (node) => withKey(node, 'run', plain ? undefined : run));
  // The port for errors goes away with the choice that made it.
  return run.on_error === 'branch' ? next : { ...next, edges: next.edges.filter((edge) => !edge.startsWith(`${id}.error>`)) };
}

const at = <T,>(list: T[] | undefined, index: number, edit: (one: T) => T | null): T[] => (list ?? []).flatMap((one, i) => (i === index ? (edit(one) ?? []) : [one]));
export const addNote = (graph: Graph, note: Note): Graph => ({ ...graph, notes: [...(graph.notes ?? []), note] });
export const editNote = (graph: Graph, index: number, edit: (note: Note) => Note | null): Graph => ({ ...graph, notes: at(graph.notes, index, edit) });
export const editGroup = (graph: Graph, index: number, edit: (group: Group) => Group | null): Graph => ({ ...graph, groups: at(graph.groups, index, edit) });
/** A node stands in one group only. */
export function addGroup(graph: Graph, title: string, ids: readonly string[]): Graph {
  const others = (graph.groups ?? []).map((group) => ({ ...group, nodes: group.nodes.filter((id) => !ids.includes(id)) })).filter((group) => group.nodes.length > 0);
  return { ...graph, groups: [...others, { title, nodes: [...ids] }] };
}
