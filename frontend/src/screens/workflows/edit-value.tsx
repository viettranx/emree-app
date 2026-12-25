import { useState } from 'react';
import type { Value } from '../../api/localai/internal/flow';
import { NumberField } from '../../components/number-field';
import { Switch } from '../../components/switch';
import { TextArea } from '../../components/text-area';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { readTable, tellCell } from './value-parts';

const MOST_ROWS = 200;
const MOST_ITEMS = 50;

/** What can be changed right in a question. Everything else can only be looked at. */
export function canEdit(value: Value): boolean {
  if (value.gap) return false;
  if (value.list) return (value.items ?? []).length <= MOST_ITEMS && (value.items ?? []).every((one) => one.kind === 'text' && !one.list && !one.gap);
  if (value.kind === 'table') return (readTable(value.data)?.rows.length ?? Infinity) <= MOST_ROWS;
  return value.kind === 'text' || value.kind === 'number' || value.kind === 'bool';
}

export function EditValue({ value, onChange }: { value: Value; onChange: (value: Value) => void }) {
  const label = t('flow.your_change');
  const data = (next: unknown): Value => ({ ...value, data: next });
  if (value.list) {
    const items = value.items ?? [];
    return <div className="flex flex-col gap-3">{items.map((one, i) => <TextArea key={i} label={t('flow.nth', { n: String(i + 1) })} rows={3} value={String(one.data ?? '')} onChange={(text) => onChange({ ...value, items: items.map((other, x) => (x === i ? { ...other, data: text } : other)) })} />)}</div>;
  }
  if (value.kind === 'number') return <NumberField label={label} value={typeof value.data === 'number' ? value.data : undefined} onChange={(next) => next !== undefined && onChange(data(next))} />;
  if (value.kind === 'bool') return <div className="flex items-center gap-3 text-[13.5px]"><Switch label={label} checked={value.data === true} onChange={(on) => onChange(data(on))} />{t(value.data === true ? 'flow.yes' : 'flow.no')}</div>;
  if (value.kind === 'table') return <EditTable data={value.data} onChange={(table) => onChange(data(table))} />;
  return <TextArea label={label} unseen rows={8} value={String(value.data ?? '')} onChange={(text) => onChange(data(text))} />;
}

/** A cell that held a number stays a number while what is typed is one. */
function EditTable({ data, onChange }: { data: unknown; onChange: (table: unknown) => void }) {
  const table = readTable(data);
  const [first] = useState(table);
  if (!table) return null;
  const set = (y: number, x: number, text: string) => {
    const next = typeof first?.rows[y]?.[x] === 'number' && String(Number(text)) === text ? Number(text) : text;
    onChange({ ...table, rows: table.rows.map((row, i) => (i === y ? row.map((cell, k) => (k === x ? next : cell)) : row)) });
  };
  return (
    <div data-may-scroll className="max-h-[420px] overflow-auto rounded-xl border border-border">
      <table className="w-full border-collapse text-left text-[13px]">
        <thead className="sticky top-0 z-10 bg-surface-popover"><tr>{table.columns.map((name, i) => <th key={i} scope="col" className="min-w-32 border-b border-border px-3 py-2 font-semibold">{name}</th>)}</tr></thead>
        <tbody>
          {table.rows.map((row, y) => (
            <tr key={y} className="border-t border-border first:border-t-0">
              {table.columns.map((name, x) => (
                <td key={x} className="border-l border-border p-0 first:border-l-0">
                  <input value={typeof row[x] === 'object' ? tellCell(row[x]) : String(row[x] ?? '')} aria-label={t('flow.cell', { column: name, n: String(y + 1) })} onChange={(event) => set(y, x, event.target.value)} className={`h-9 w-full min-w-32 bg-transparent px-3 ${FOCUS}`} />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
