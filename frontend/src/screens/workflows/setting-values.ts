import type { Manifest, Setting } from '../../api/localai/internal/flow';
import { isRecord, type GraphNode, type Params } from './graph';

/** What a setting is worth: what the person chose, or the default. */
export function valueOf(setting: Setting, params: Params | undefined): unknown {
  return params?.[setting.id] ?? setting.default;
}

/** Some settings only count when another one has a certain value. */
export function isShown(setting: Setting, manifest: Manifest, params: Params | undefined): boolean {
  return Object.entries(setting.show_if ?? {}).every(([id, wanted]) => {
    const other = manifest.settings?.find((one) => one.id === id);
    return !!other && valueOf(other, params) === wanted;
  });
}

const EMPTY = (value: unknown) => value === undefined || value === null || value === '' || (Array.isArray(value) && value.length === 0);

/** Sets a value, or takes it out when it says nothing the default does not say. A cleared default is kept: it is a choice too. */
export function withValue(setting: Setting, params: Params | undefined, value: unknown): Params {
  const next = { ...params };
  if (value === undefined || JSON.stringify(value) === JSON.stringify(setting.default) || (EMPTY(value) && EMPTY(setting.default))) delete next[setting.id];
  else next[setting.id] = value;
  return next;
}

/** A piece of a text with variables: Segment in internal/flow/settings.go. */
export type Segment = { text?: string; var?: string; field?: string; auto?: string; label?: string; format?: string; empty?: string };

const text = (value: unknown) => (typeof value === 'string' ? value : undefined);
/** Reads a text with variables from a file that may come from anybody. A plain text counts as one piece. */
export function readSegments(value: unknown): Segment[] {
  if (typeof value === 'string') return value ? [{ text: value }] : [];
  if (!Array.isArray(value)) return [];
  return value.filter(isRecord).map((one) => {
    const { text: words, var: variable, field, auto, label, format, empty } = one;
    const known = { text: text(words), var: text(variable), field: text(field), auto: text(auto), label: text(label), format: text(format), empty: text(empty) };
    return Object.fromEntries(Object.entries(known).filter(([, part]) => part !== undefined));
  });
}

/** A text with variables as one line of words, each variable in brackets. */
export const tellSegments = (value: unknown) => readSegments(value).map((one) => one.text ?? `[${one.label ?? one.field ?? '…'}]`).join('');

/** The variables in the texts of a node. Each one is a port of its own. */
export function variablesOf(node: GraphNode, manifest: Manifest): { id: string; label: string }[] {
  const found = new Map<string, string>();
  for (const setting of manifest.settings ?? []) {
    if (setting.control !== 'prompt') continue;
    for (const { var: id, label } of readSegments(valueOf(setting, node.params))) if (id && !found.has(id)) found.set(id, label || id);
  }
  return [...found].map(([id, label]) => ({ id, label }));
}
