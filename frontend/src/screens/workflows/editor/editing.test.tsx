import { describe, expect, it } from 'vitest';
import meeting from '../../../../../internal/flow/nodes/ready/meeting-minutes.json?raw';
import kinds from '../../../../tools/fake-manifests.json?raw';
import { Manifest } from '../../../api/localai/internal/flow';
import { byKind, readGraph, type Graph } from '../graph';
import { inputsOf } from '../ports';
import { refusalOf } from '../wiring';
import { arranged } from './arrange';
import { addTied, connect } from './connect';
import { addGroup, addNode, duplicate, moveNodes, removeNodes, setParams } from './edit-graph';
import { changed, newHistory, redone, undone } from './history';

const manifests = byKind(JSON.parse(kinds).map((one: unknown) => Manifest.createFrom(one)));
const graph = (): Graph => readGraph(JSON.parse(meeting));
const wire = (from: string, out: string, to: string, into: string) => ({ from, out, to, in: into });
const manifest = (type: string) => {
  const found = manifests[type];
  if (!found) throw new Error(`no such kind: ${type}`);
  return found;
};

describe('undo', () => {
  it('takes changes with one step back together, and forgets what was undone after a new change', () => {
    let history = newHistory('a');
    history = changed(history, 'ab', 'title');
    history = changed(history, 'abc', 'title');
    history = changed(history, 'moved');
    expect(undone(history).now).toBe('abc');
    expect(undone(undone(history)).now).toBe('a');
    expect(redone(undone(undone(history))).now).toBe('abc');
    expect(changed(undone(history), 'other').future).toEqual([]);
    expect(changed(history, 'moved')).toBe(history);
  });
});

describe('editing a graph', () => {
  it('takes the wires and the place in a group away with a node', () => {
    const next = removeNodes(addGroup(graph(), 'Rút ý', ['sum', 'facts']), new Set(['sum']));
    expect(next.nodes.some(({ id }) => id === 'sum')).toBe(false);
    expect(next.edges.filter((edge) => /(^|>)sum\./.test(edge))).toEqual([]);
    expect(next.groups?.[0]?.nodes).toEqual(['facts']);
  });

  it('copies nodes with the wires between them, under new ids', () => {
    const made = duplicate(graph(), ['fix', 'sum']);
    const [fix, sum] = made?.ids ?? [];
    expect(made?.graph.nodes).toHaveLength(graph().nodes.length + 2);
    expect(made?.graph.edges).toContain(`${fix}.o>${sum}.t`);
    expect(new Set(made?.graph.nodes.map(({ id }) => id)).size).toBe(graph().nodes.length + 2);
  });

  it('refuses more nodes than Go stores', () => {
    const full = { ...graph(), nodes: Array.from({ length: 500 }, (_, i) => ({ id: `n${i}`, type: 'in.text@1', pos: [0, 0] as [number, number] })) };
    expect(addNode(full, manifest('in.text'), [0, 0])).toBeNull();
  });

  it('changes only the node that moved', () => {
    const before = graph();
    const next = moveNodes(before, new Map([['sum', [5, 6]]]));
    expect(next.nodes.find(({ id }) => id === 'sum')?.pos).toEqual([5, 6]);
    expect(next.nodes.find(({ id }) => id === 'fix')).toBe(before.nodes.find(({ id }) => id === 'fix'));
  });

  it('takes the wire away when its variable leaves the text', () => {
    const next = setParams(graph(), 'form', { template: [{ text: 'chỉ còn chữ' }] }, manifests, inputsOf);
    expect(next.edges).not.toContain('sum.o>form.v_sum');
    expect(next.edges).toContain('facts.d>form.d');
  });

  it('puts every node to the right of what it needs', () => {
    const places = arranged(graph(), () => undefined);
    const x = (id: string) => places.get(id)?.[0] ?? 0;
    for (const edge of graph().edges) {
      const [from = '', to = ''] = edge.split('>').map((end) => end.split('.')[0]);
      expect(x(to)).toBeGreaterThan(x(from));
    }
  });
});

describe('wires', () => {
  it('accepts every wire of the built-in workflow', () => {
    const ready = graph();
    for (const edge of ready.edges) {
      const [from = '', to = ''] = edge.split('>');
      const [source = '', out = ''] = from.split('.');
      const [target = '', into = ''] = to.split('.');
      expect(refusalOf({ ...ready, edges: ready.edges.filter((one) => one !== edge) }, manifests, wire(source, out, target, into)), edge).toBeNull();
    }
  });

  it('refuses a kind the port does not take, and says which ones it takes', () => {
    expect(refusalOf(graph(), manifests, wire('words', 't', 'write', 'a'))).toMatchObject({ reason: 'kind', got: 'text' });
  });

  it('refuses a loop, a node with itself, the same wire twice, and a port that is not there', () => {
    expect(refusalOf(graph(), manifests, wire('fix', 'o', 'write', 'w'))?.reason).toMatch(/loop|kind/);
    expect(refusalOf(graph(), manifests, wire('sum', 'o', 'fix', 'w'))).toEqual({ reason: 'loop' });
    expect(refusalOf(graph(), manifests, wire('sum', 'o', 'sum', 't'))).toEqual({ reason: 'same_node' });
    expect(refusalOf(graph(), manifests, wire('fix', 'o', 'sum', 't'))).toEqual({ reason: 'twice' });
    expect(refusalOf(graph(), manifests, wire('fix', 'o', 'sum', 'nothing'))).toEqual({ reason: 'no_port' });
  });

  it('replaces the wire of a port that takes one', () => {
    const answer = connect(graph(), manifests, wire('name', 't', 'sum', 't'), {});
    const into = 'graph' in answer ? answer.graph.edges.filter((edge) => edge.endsWith('>sum.t')) : [];
    expect(into).toEqual(['name.t>sum.t']);
  });

  it('ties a new node to the wire that was dropped on nothing', () => {
    const added = addTied(graph(), manifests, manifest('ai.ask'), [0, 0], { node: 'name', port: 't', side: 'out' });
    expect(added?.graph.edges.some((edge) => edge.startsWith(`name.t>${added.id}.`))).toBe(true);
  });
});
