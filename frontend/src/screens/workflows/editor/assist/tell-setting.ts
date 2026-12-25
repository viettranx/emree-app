import type { Setting } from '../../../../api/localai/internal/flow';
import { tellNumber } from '../../../../lib/read-number';
import { t } from '../../../../lib/translate';
import { isRecord } from '../../graph';
import { tellSegments } from '../../setting-values';

const words = (value: unknown) => (typeof value === 'string' ? value : typeof value === 'number' ? tellNumber(value) : '');
/** The parts of a list that name its lines: internal/flow/settings.go. */
const NAMES = ['title', 'name', 'column', 'field', 'text'];

function tellRecord(record: Record<string, unknown>): string {
  if ('from' in record || 'to' in record) return `${words(record.from)} → ${words(record.to)}`;
  return NAMES.map((key) => words(record[key])).find(Boolean) ?? '';
}

/** A setting as a person reads it, or nothing when it is empty. Values come from a model, so nothing about them is certain. */
export function tellSetting(setting: Setting | undefined, given: unknown, modelName: (id: string) => string): string {
  const value = given ?? setting?.default;
  const option = (id: unknown) => setting?.options?.find((one) => one.id === id)?.title_vi ?? words(id);
  if (setting?.control === 'model') return typeof value === 'string' && value ? modelName(value) : t('flow.model_auto');
  if (setting?.control === 'prompt') return tellSegments(value).trim();
  if (typeof value === 'boolean') return t(value ? 'flow.yes' : 'flow.no');
  if (typeof value === 'number') return [tellNumber(value), setting?.unit_vi].filter(Boolean).join(' ');
  if (Array.isArray(value)) return value.map((one) => (isRecord(one) ? tellRecord(one) : option(one))).filter(Boolean).join(', ');
  if (isRecord(value)) return tellRecord(value);
  return option(value).trim();
}
