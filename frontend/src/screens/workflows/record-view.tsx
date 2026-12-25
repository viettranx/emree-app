import { t } from '../../lib/translate';
import { isRecord } from './graph';
import { TableView } from './table-view';
import { tellCell } from './value-parts';

const DEEPEST = 4;
const MOST = 100;

/** Data without a kind of its own: names with their values. Rows of the same record become a table. */
export function RecordView({ data, depth = 0 }: { data: unknown; depth?: number }) {
  if (depth > DEEPEST) return <span className="[overflow-wrap:anywhere]">{tellCell(data).slice(0, 2000)}</span>;
  if (Array.isArray(data)) {
    if (data.length === 0) return <span className="text-text-muted">{t('flow.empty_value')}</span>;
    if (data.every(isRecord)) return <TableView data={asTable(data)} />;
    return <ul className="list-disc pl-5">{data.slice(0, MOST).map((one, i) => <li key={i}><RecordView data={one} depth={depth + 1} /></li>)}</ul>;
  }
  if (isRecord(data)) {
    return (
      <dl className="flex flex-col gap-2.5">
        {Object.entries(data).slice(0, MOST).map(([name, value]) => (
          <div key={name} className={typeof value === 'object' && value !== null ? '' : 'grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-3'}>
            <dt className="mb-0.5 text-[13px] font-medium text-text-secondary [overflow-wrap:anywhere]">{name}</dt>
            <dd className="min-w-0 text-[13.5px]"><RecordView data={value} depth={depth + 1} /></dd>
          </div>
        ))}
      </dl>
    );
  }
  if (data === null || data === undefined || data === '') return <span className="text-text-muted">{t('flow.unknown')}</span>;
  if (typeof data === 'boolean') return <>{t(data ? 'flow.yes' : 'flow.no')}</>;
  return <span className="whitespace-pre-wrap [overflow-wrap:anywhere]">{tellCell(data)}</span>;
}

function asTable(rows: Record<string, unknown>[]) {
  const columns = [...new Set(rows.flatMap(Object.keys))];
  return { columns, rows: rows.map((row) => columns.map((name) => row[name])) };
}
