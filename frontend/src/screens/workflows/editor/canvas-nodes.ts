import type { Edge, Node } from '@xyflow/react';
import type { Graph } from '../graph';
import type { WireLook } from './cards';

/** A note has no name of its own in the file, only its place in the list. */
export const noteId = (index: number) => `note:${index}`;
export const indexOfNote = (id: string) => (id.startsWith('note:') ? Number(id.slice(5)) : -1);

/** What the library draws: the nodes and the notes of the graph, with what it has measured before. */
export function toNodes(graph: Graph, chosen: readonly string[], before: readonly Node[]): Node[] {
  const old = new Map(before.map((node) => [node.id, node]));
  const node = (id: string, type: string, [x, y]: [number, number], data: Record<string, unknown>): Node => {
    const known = old.get(id);
    const selected = chosen.includes(id);
    if (known && known.position.x === x && known.position.y === y && !!known.selected === selected) return known;
    return { ...known, id, type, data, position: { x, y }, selected };
  };
  return [...graph.nodes.map((one) => node(one.id, 'step', one.pos, {})), ...(graph.notes ?? []).map((note, index) => node(noteId(index), 'note', note.pos, { index }))];
}

export const toEdges = (wires: WireLook[], chosen: readonly string[]): Edge[] =>
  wires.map(({ id, source, sourceHandle, target, targetHandle }) => ({ id, type: 'wire', source, sourceHandle, target, targetHandle, selected: chosen.includes(id) }));
