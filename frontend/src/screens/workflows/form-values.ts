import type { FormNode } from '../../api/localai/internal/api';
import type { FileRef } from '../../api/localai/internal/flow';
import { isRecord } from './graph';

/** One thing the person fills in before a run, read from the settings of its node. */
export type FormField = { node: string; name: string; hint: string; required: boolean } & (
  | { control: 'text'; lines: boolean; most?: number; start: string }
  | { control: 'number'; least?: number; most?: number; unit: string; start?: number }
  | { control: 'switch'; start: boolean }
  | { control: 'choice' | 'choices'; options: string[] }
  | { control: 'files'; endings: string[]; many: boolean; max_size: number; /** The workflow wants photos too. */ photos: boolean; /** The node that makes a report of the file, or nothing, and the place of the file in it. */ report: string; table: number }
);
export type FormValues = Record<string, unknown>;

const words = (value: unknown) => (typeof value === 'string' ? value : '');
const amount = (value: unknown) => (typeof value === 'number' ? value : undefined);

/** title: the name of the node on the canvas, for a kind that has no name of its own. */
export function readField({ node, type, settings: s, endings, many, max_size, report, table }: FormNode, title: string): FormField | null {
  const same = { node, name: words(s.name) || title, hint: words(s.hint), required: s.required === true };
  switch (type.split('@')[0]) {
    case 'in.text':
      return { ...same, control: 'text', lines: s.lines === true, most: amount(s.max), start: words(s.default) };
    case 'in.number':
      return { ...same, control: 'number', least: amount(s.min), most: amount(s.max), unit: words(s.unit), start: amount(s.default) };
    case 'in.bool':
      return { ...same, control: 'switch', required: false, start: s.default === true };
    case 'in.choice':
      return { ...same, control: s.multiple === true ? 'choices' : 'choice', required: true, options: Array.isArray(s.options) ? s.options.filter((one) => typeof one === 'string') : [] };
    case 'in.file':
    case 'in.files':
    case 'in.media':
    case 'in.image':
    case 'in.images':
      return { ...same, control: 'files', endings: endings ?? [], many, max_size, photos: Array.isArray(s.types) && s.types.includes('picture'), report: report ?? '', table: table ?? 0 };
    case 'flow.value': // a fixed value that may also be changed here
      if (s.kind === 'number') return { ...same, control: 'number', unit: '', start: amount(s.value) };
      if (s.kind === 'bool') return { ...same, control: 'switch', start: s.value === true };
      return { ...same, control: 'text', lines: false, start: words(s.value) };
    default:
      return null;
  }
}

/** What stands in a field: what was typed, or what the workflow has ready. Go uses the ready one for an empty field too. */
export function shownValue(field: FormField, values: FormValues): unknown {
  if (field.node in values) return values[field.node];
  return 'start' in field ? field.start : field.control === 'choice' ? field.options[0] : undefined;
}

export const isFileRef = (value: unknown): value is FileRef => isRecord(value) && typeof value.id === 'string' && typeof value.name === 'string';
export function filesIn(value: unknown): FileRef[] {
  return (Array.isArray(value) ? value : [value]).filter(isFileRef);
}

/** The form Go takes. What is empty is left out. */
export function toForm(fields: FormField[], values: FormValues): FormValues {
  const form: FormValues = {};
  for (const field of fields) {
    const value = shownValue(field, values);
    if (value === undefined || (Array.isArray(value) && value.length === 0)) continue;
    form[field.node] = value;
  }
  return form;
}
