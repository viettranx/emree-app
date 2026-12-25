import type { Manifest, Setting } from '../../api/localai/internal/flow';
import { manifestOf, readWire, type Graph, type GraphNode, type Manifests, type Wire } from './graph';
import { isShown, valueOf, variablesOf } from './setting-values';

/** A place where a wire can end. `list`: it takes several wires. `source`: which part of the node it belongs to. */
export type InPort = { id: string; title: string; kinds: string[]; optional: boolean; list: boolean; whole: boolean; source: 'port' | 'setting' | 'variable' };
/** What comes out. An empty kind is not known yet, because it follows from an input without a wire. */
export type OutPort = { id: string; title: string; kind: string; list: boolean };

export const ERROR_PORT = 'error';
/** As in internal/flow: the numbers a repeated port may have, and what a wire may bring to a setting or a variable. */
const MAX_REPEAT = 50;
const SETTING_KINDS: Record<string, string> = { text: 'text', textarea: 'text', prompt: 'text', select: 'text', segmented: 'text', number: 'number', slider: 'number', toggle: 'bool' };
export const VARIABLE_KINDS = ['text', 'number', 'bool', 'json', 'transcript', 'table', 'file'];

/** Whether a setting can get its value from another node, as things are now. */
export const takesWire = (setting: Setting, manifest: Manifest, node: GraphNode) => !!setting.portable && isShown(setting, manifest, node.params);

/** The ports on the left of a node. `plugs`: settings the person wants to feed by a wire that is not there yet. */
export function inputsOf(node: GraphNode, manifest: Manifest, wired: readonly string[], plugs: readonly string[] = []): InPort[] {
  const ports: InPort[] = [];
  for (const port of manifest.inputs ?? []) {
    const { id, title_vi: title, kinds, optional = false, list = false, whole = false, repeat } = port;
    const same = { title, kinds: kinds ?? [], whole, source: 'port' as const };
    if (!repeat) {
      ports.push({ ...same, id, optional, list });
      continue;
    }
    // The used ones, and always a free one for the next thing.
    const numbers = wired.filter((one) => one.startsWith(`${id}_`)).map((one) => Number(one.slice(id.length + 1))).filter((n) => n >= 1 && n <= MAX_REPEAT).sort((a, b) => a - b);
    const next = (numbers.at(-1) ?? 0) + 1;
    const all = next <= MAX_REPEAT ? [...numbers, next] : numbers;
    ports.push(...all.map((n) => ({ ...same, id: `${id}_${n}`, title: all.length > 1 ? `${title} ${n}` : title, optional: optional || numbers.length > 0, list: false })));
  }
  for (const { id, label } of variablesOf(node, manifest)) ports.push({ id, title: label, kinds: VARIABLE_KINDS, optional: true, list: false, whole: false, source: 'variable' });
  for (const setting of manifest.settings ?? []) {
    if (!takesWire(setting, manifest, node) || !(wired.includes(setting.id) || plugs.includes(setting.id))) continue;
    ports.push({ id: setting.id, title: setting.title_vi, kinds: [SETTING_KINDS[setting.control] ?? 'text'], optional: true, list: false, whole: false, source: 'setting' });
  }
  return ports;
}

type Kinds = { kind: string; depth: number };

/** What every output of a graph gives, worked out along the wires. A loop ends with "not known". */
export class Outputs {
  private known = new Map<string, Map<string, Kinds>>();
  private nodes: Map<string, GraphNode>;
  private into = new Map<string, Wire[]>();

  constructor(graph: Graph, private manifests: Manifests) {
    this.nodes = new Map(graph.nodes.map((node) => [node.id, node]));
    for (const edge of graph.edges) {
      const wire = readWire(edge);
      this.into.set(wire.to, [...(this.into.get(wire.to) ?? []), wire]);
    }
  }

  wiresInto = (node: string): Wire[] => this.into.get(node) ?? [];

  of(id: string): OutPort[] {
    const node = this.nodes.get(id);
    const manifest = node && manifestOf(node, this.manifests);
    if (!node || !manifest) return [];
    const kinds = this.kinds(node, manifest);
    const outputs = (manifest.outputs ?? []).map(({ id: out, title_vi: title }) => ({ id: out, title, kind: kinds.get(out)?.kind ?? '', list: (kinds.get(out)?.depth ?? 0) > 0 }));
    const failed = kinds.get(ERROR_PORT);
    return failed ? [...outputs, { id: ERROR_PORT, title: '', kind: failed.kind, list: failed.depth > 0 }] : outputs;
  }

  private kinds(node: GraphNode, manifest: Manifest): Map<string, Kinds> {
    const before = this.known.get(node.id);
    if (before) return before;
    const result = new Map<string, Kinds>();
    this.known.set(node.id, result); // stands there for a loop that comes back
    const wires = this.wiresInto(node.id);
    const coming = (port: string, repeat: boolean) => {
      const wire = wires.find((one) => one.in === port || (repeat && one.in.startsWith(`${port}_`)));
      const from = wire && this.nodes.get(wire.from);
      const source = from && manifestOf(from, this.manifests);
      return wire && source ? this.kinds(from, source).get(wire.out) : undefined;
    };
    // A list into a port for one thing means one call for each thing, and so a list behind it.
    const mapped = !node.disabled && wires.some((wire) => {
      const port = manifest.inputs?.find((one) => one.id === wire.in || (one.repeat && wire.in.startsWith(`${one.id}_`)));
      const depth = coming(wire.in, false)?.depth ?? 0;
      return !port?.whole && depth > (port?.list || port?.repeat ? 1 : 0);
    });
    for (const output of manifest.outputs ?? []) {
      let kind: string = output.kind ?? '';
      let depth = output.list || (output.list_if && settingValue(manifest, node, output.list_if) === true) ? 1 : 0;
      if (output.kind_from) kind = String(settingValue(manifest, node, output.kind_from) ?? '');
      if (output.same_as) {
        const port = manifest.inputs?.find((one) => one.id === output.same_as);
        const from = coming(output.same_as, !!port?.repeat);
        kind = from?.kind ?? '';
        if (port?.whole) depth = from?.depth ?? 0;
      }
      result.set(output.id, { kind, depth: depth + (mapped ? 1 : 0) });
    }
    if (node.run?.on_error === 'branch') result.set(ERROR_PORT, { kind: 'text', depth: mapped ? 1 : 0 });
    return result;
  }
}

function settingValue(manifest: Manifest, node: GraphNode, id: string): unknown {
  const setting = manifest.settings?.find((one) => one.id === id);
  return setting && valueOf(setting, node.params);
}
