import { CircleHelp, FolderOpen, RefreshCw, TableProperties, TriangleAlert, X } from 'lucide-react';
import { Button } from '../../components/button';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { ListRow } from '../../components/list-row';
import { StateIcon } from '../../components/state-icon';
import { takesFiles } from '../../lib/block-file-drop';
import { t } from '../../lib/translate';
import { ColumnGuess } from './column-guess';
import { ColumnPairs } from './column-pairs';
import { ColumnPick } from './column-pick';
import type { TableNeed } from './report-api';
import { inSentence, nextTable, tellCount } from './report-text';

export type TableCalls = { onPick: (table: string) => void; onDrop: (table: string) => void; onAssign: (table: string, role: string, column: string) => void; onAgree: (table: string, columns: Record<string, string>) => void };
type Props = TableCalls & { session: string; tables: TableNeed[]; busy: boolean };

/** Other tables the template can use, like the payables beside the receivables. The report opens without them too. */
export function MoreTables({ tables, busy, ...calls }: Props) {
  const more = tables.slice(1);
  if (more.length === 0) return null;
  const next = nextTable(tables);
  return (
    <section className="flex flex-col gap-2.5">
      <div>
        <h2 className="text-[15px] font-semibold">{t('report.more_tables')}</h2>
        <p className="text-[13px] text-text-secondary">{t('report.more_tables_text')}</p>
      </div>
      {more.map((table) => table.filled
        ? <FilledTable key={table.id} table={table} busy={busy} {...calls} />
        : (
          <div key={table.id} {...(table === next && takesFiles('report'))} className="rounded-xl [&.file-drop-target-active]:outline-2 [&.file-drop-target-active]:outline-accent">
            <ListRow framed tone="muted" icon={TableProperties} title={table.name} detail={table.about}>
              <Button size="sm" icon={FolderOpen} disabled={busy} aria-label={t('report.more_pick', { name: table.name })} onClick={() => calls.onPick(table.id)}>{t('document.pick')}</Button>
            </ListRow>
          </div>
        ))}
    </section>
  );
}

function FilledTable({ session, table, busy, onPick, onDrop, onAssign, onAgree }: TableCalls & { session: string; table: TableNeed; busy: boolean }) {
  const { id, name, file, sheet, rows, columns, roles, ask, missing } = table;
  // Both are answered in the same way here: point at the column.
  const open = [...missing, ...ask.map(({ role, name }) => ({ id: role, name }))];
  const known = roles.filter((role) => !open.some((one) => one.id === role.id));
  return (
    <div role="group" aria-label={name} className="flex flex-col gap-2">
      <ListRow framed tone="muted" icon={<FileBadge name={file} />} title={name} detail={[file, sheet, t('report.rows', { n: tellCount(rows) })].filter(Boolean).join(' · ')}>
        {missing.length > 0 ? <StateIcon icon={TriangleAlert} tone="slow" label={t('report.file_lacks')} /> : ask.length > 0 && <StateIcon icon={CircleHelp} tone="slow" label={t('report.file_asks')} />}
        <IconButton size="sm" icon={RefreshCw} label={t('report.pick_other')} disabled={busy} onClick={() => onPick(id)} />
        <IconButton size="sm" icon={X} label={t('report.more_drop')} disabled={busy} onClick={() => onDrop(id)} />
      </ListRow>
      <ColumnGuess auto={missing.length > 0} session={session} table={table} busy={busy} onAgree={(columns) => onAgree(id, columns)}>
        {open.length > 0 && (
          <div className="flex flex-col gap-2 rounded-xl border border-warning/40 bg-warning/10 px-4 py-3 text-[13px]">
            {open.map((one) => <span key={one.id} className="flex min-w-0 flex-wrap items-center justify-between gap-2.5"><b className="font-medium">{t('report.which', { name: inSentence(one.name) })}</b><ColumnPick needed label={one.name} columns={columns} value="" disabled={busy} onChange={(column) => onAssign(id, one.id, column)} /></span>)}
          </div>
        )}
      </ColumnGuess>
      <ColumnPairs roles={known} columns={columns} busy={busy} onChange={(role, column) => onAssign(id, role, column)} />
    </div>
  );
}
