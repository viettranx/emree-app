import { CircleCheck, CircleHelp, RefreshCw, TriangleAlert } from 'lucide-react';
import { Checkbox } from '../../components/checkbox';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { ListRow } from '../../components/list-row';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { ColumnGuess } from './column-guess';
import { ColumnPairs } from './column-pairs';
import { ColumnQuestion } from './column-question';
import { MissingColumns } from './missing-columns';
import { MoreTables, type TableCalls } from './more-tables';
import type { Card, Opened } from './report-api';
import { tellCount, tellDay } from './report-text';

type Props = {
  opened: Opened;
  busy: boolean;
  /** What is chosen where the app asks, by role. */
  answers: Record<string, string>;
  remember: boolean;
  onRemember: (remember: boolean) => void;
  onAnswer: (role: string, column: string) => void;
  /** Says at once what a column is. */
  onAssign: (role: string, column: string) => void;
  /** The person agreed to what the model thinks. */
  onAgree: (columns: Record<string, string>) => void;
  onPick: () => void;
  onInstead: (template: Card) => void;
  /** What can be done with the other tables. */
  more: TableCalls;
};

/** What was found in the file. Something is only asked when the app cannot be sure. */
export function ColumnsStep({ opened, busy, answers, remember, onRemember, onAnswer, onAssign, onAgree, onPick, onInstead, more }: Props) {
  const { session, instead, sample, file, rows, from, to, ask, missing, roles, columns, tables } = opened;
  const [table] = tables;
  const remembering = <Checkbox label={t('report.remember')} checked={remember} onChange={onRemember} />;
  const main = roles.findLast(({ needed, column }) => needed && column);
  const found = [main && t('report.found_main', { role: main.name, column: main.column }), from && to && t('report.found_days', { from: tellDay(from), to: tellDay(to) })].filter(Boolean).join(' ');
  const lacking = <MissingColumns opened={opened} busy={busy} onChange={onAssign} onInstead={onInstead} />;
  // A file that another template fits is more likely the wrong file than one with unusual names.
  const lacks = table ? <ColumnGuess auto={!instead.some(({ fits }) => fits)} session={session} table={table} busy={busy} onAgree={onAgree}>{lacking}</ColumnGuess> : lacking;
  return (
    <>
      <ListRow framed tone="muted" icon={<FileBadge name={file} />} title={file} detail={t('report.rows', { n: tellCount(rows) })}>
        {missing.length > 0 ? <StateIcon icon={TriangleAlert} tone="slow" label={t('report.file_lacks')} /> : ask.length > 0 && <StateIcon icon={CircleHelp} tone="slow" label={t('report.file_asks')} />}
        <IconButton size="sm" icon={RefreshCw} label={t('report.pick_other')} disabled={busy} onClick={onPick} />
      </ListRow>
      {missing.length > 0 ? lacks : (
        <>
          {ask.map((question, i) => <ColumnQuestion key={question.role} question={question} columns={columns} value={answers[question.role] ?? ''} busy={busy} onChange={(column) => onAnswer(question.role, column)}>{i === ask.length - 1 && remembering}</ColumnQuestion>)}
          {ask.length === 0 && (
            <div className="flex items-start gap-3 rounded-xl border border-border bg-surface-primary px-4 py-3.5">
              <CircleCheck className="mt-0.5 size-5 shrink-0 text-success" aria-hidden />
              <div className="min-w-0"><b className="block font-semibold">{t('report.found_all')}</b>{found && <p className="text-[13px] leading-[1.6] text-text-secondary [overflow-wrap:anywhere]">{found}</p>}</div>
            </div>
          )}
          <ColumnPairs roles={roles.filter(({ id }) => !ask.some(({ role }) => role === id))} columns={columns} busy={busy} onChange={onAssign}>{ask.length === 0 && remembering}</ColumnPairs>
          {!sample && table && ask.length === 0 && <ColumnGuess session={session} table={table} busy={busy} onAgree={onAgree} />}
          <MoreTables session={session} tables={tables} busy={busy} {...more} />
        </>
      )}
    </>
  );
}
