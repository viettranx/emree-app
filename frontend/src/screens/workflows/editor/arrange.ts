import { readWire, type Graph } from '../graph';

const COLUMN = 300;
const GAP = 36;
/** What a node is taken for that was never drawn. */
const USUAL_HEIGHT = 110;

/** New places for all nodes: every node stands right of what it needs, in the order that crosses the fewest wires at a glance. */
export function arranged(graph: Graph, heightOf: (id: string) => number | undefined): Map<string, [number, number]> {
  const needs = new Map<string, string[]>(graph.nodes.map((node) => [node.id, []]));
  for (const edge of graph.edges) {
    const { from, to } = readWire(edge);
    if (needs.has(from)) needs.get(to)?.push(from);
  }
  const columns = new Map<string, number>();
  const columnOf = (id: string, path: ReadonlySet<string>): number => {
    const known = columns.get(id);
    if (known !== undefined) return known;
    const before = (needs.get(id) ?? []).filter((one) => !path.has(one));
    const column = before.length ? 1 + Math.max(...before.map((one) => columnOf(one, new Set([...path, id])))) : 0;
    columns.set(id, column);
    return column;
  };
  const rows: string[][] = [];
  const byHeight = [...graph.nodes].sort((a, b) => a.pos[1] - b.pos[1]);
  for (const { id } of byHeight) (rows[columnOf(id, new Set())] ??= []).push(id);

  const places = new Map<string, [number, number]>();
  const middle = (id: string) => (places.get(id)?.[1] ?? 0) + (heightOf(id) ?? USUAL_HEIGHT) / 2;
  rows.forEach((column, x) => {
    const wanted = new Map(column.map((id, i) => {
      const before = (needs.get(id) ?? []).filter((one) => places.has(one));
      return [id, before.length ? before.reduce((sum, one) => sum + middle(one), 0) / before.length : i * (USUAL_HEIGHT + GAP)];
    }));
    let y = -Infinity;
    for (const id of [...column].sort((a, b) => (wanted.get(a) ?? 0) - (wanted.get(b) ?? 0))) {
      const height = heightOf(id) ?? USUAL_HEIGHT;
      y = Math.max(y, Math.round((wanted.get(id) ?? 0) - height / 2));
      places.set(id, [x * COLUMN, y]);
      y += height + GAP;
    }
  });
  return places;
}
