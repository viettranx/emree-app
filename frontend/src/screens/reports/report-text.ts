import { formatCount } from '../../lib/count-letters';
import { formatDay } from '../../lib/format';
import { t, type TextKey } from '../../lib/translate';
import type { TableNeed } from './report-api';

/** "2026-12-24" as "24/12/2026". */
export const tellDay = (iso: string) => formatDay(iso.slice(0, 10));

/** "01/12 – 24/12/2026". The year stands once when both days have the same. */
export function tellDays(from: string, to: string): string {
  if (!from || !to) return '';
  return `${formatDay(from.slice(0, 10), from.slice(0, 4) !== to.slice(0, 4))} – ${tellDay(to)}`;
}

/** Why the assistant wrote nothing: the codes of internal/reports/desk.go. */
const REASONS: Record<string, TextKey> = { no_model: 'report.why_no_model', no_engine: 'report.why_no_engine', no_memory: 'report.why_no_memory', too_long: 'report.why_too_long', no_words: 'report.why_no_words' };
export const tellWhy = (code: string) => t(REASONS[code] ?? 'report.why_other');

/** "SKU", "Q4 2026" and "Dec 2026" keep their first letter. */
const KEEPS_CAPITAL = /^(\p{Lu}[\p{Lu}\d]|(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]* \d)/u;
/** A name from a template inside a sentence. */
export const inSentence = (name: string) => (KEEPS_CAPITAL.test(name) ? name : name.charAt(0).toLowerCase() + name.slice(1));

export const tellCount = formatCount;

/** The second table that takes the next dropped file. The first one is the table of the report itself. */
export const nextTable = (tables: TableNeed[]) => tables.slice(1).find(({ filled }) => !filled);
