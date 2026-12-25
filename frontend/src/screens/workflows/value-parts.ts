import type { FileRef, Value } from '../../api/localai/internal/flow';
import { formatDay } from '../../lib/format';
import { tellNumber } from '../../lib/read-number';
import { isFileRef } from './form-values';
import { isRecord } from './graph';

/** The data of a value by its kind, read with care: a graph from anybody may have made it. */
export type Table = { columns: string[]; rows: unknown[][] };
export type SaidLine = { start_ms: number; end_ms: number; text: string; heard?: string; doubt?: string };

export function readTable(data: unknown): Table | null {
  if (!isRecord(data) || !Array.isArray(data.columns)) return null;
  return { columns: data.columns.map(String), rows: Array.isArray(data.rows) ? data.rows.filter(Array.isArray) : [] };
}

export function readLines(data: unknown): SaidLine[] {
  if (!isRecord(data) || !Array.isArray(data.lines)) return [];
  return data.lines.filter(isRecord).map((line) => ({
    start_ms: Number(line.start_ms) || 0,
    end_ms: Number(line.end_ms) || 0,
    text: typeof line.text === 'string' ? line.text : '',
    ...(typeof line.heard === 'string' && { heard: line.heard }),
    ...(typeof line.doubt === 'string' && line.doubt && { doubt: line.doubt }),
  }));
}

const DAY = /^\d{4}-\d{2}-\d{2}$/;
/** One cell or a small value, as a person writes it. */
export function tellCell(value: unknown): string {
  if (value === null || value === undefined) return '';
  if (typeof value === 'number') return tellNumber(value);
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value).replace(DAY, (day) => formatDay(day));
}

/** Whether a value has nothing in it. */
export function isEmptyValue(value: Value): boolean {
  if (value.gap) return true;
  if (value.list) return !value.items?.length;
  if (value.kind === 'text') return !value.data;
  if (value.kind === 'table') return !readTable(value.data)?.columns.length;
  if (value.kind === 'transcript') return readLines(value.data).length === 0;
  return value.data === undefined || value.data === null;
}

/** The files in a value, for the buttons that save them. */
export function filesOf(value: Value): FileRef[] {
  if (value.list) return (value.items ?? []).flatMap(filesOf);
  return ['file', 'image', 'video'].includes(value.kind ?? '') && isFileRef(value.data) ? [value.data] : [];
}

/** Something to look at, not to read. */
export const isPictured = ({ kind, list }: Value) => !list && (kind === 'image' || kind === 'video');
/** A list with nothing but pictures or clips; an item that failed has only its place. */
export const arePictures = ({ list, items }: Value) => !!list && onlyPictures(items ?? []);
export const onlyPictures = (items: Value[]) => items.some(isPictured) && items.every((one) => isPictured(one) || !!one.gap);
