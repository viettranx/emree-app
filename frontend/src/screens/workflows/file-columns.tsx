import { CircleCheck, TriangleAlert } from 'lucide-react';
import { useEffect, useSyncExternalStore } from 'react';
import { Checkbox } from '../../components/checkbox';
import { Note } from '../../components/note';
import { Spinner } from '../../components/spinner';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { ColumnGuess } from '../reports/column-guess';
import { ColumnPairs } from '../reports/column-pairs';
import { ColumnPick } from '../reports/column-pick';
import { ColumnQuestion } from '../reports/column-question';
import { inSentence, tellDay } from '../reports/report-text';
import { answersOf, type ColumnsStore, type FileColumns } from './columns-store';
import { filesIn, type FormField, type FormValues } from './form-values';
import { useWorkflowsStore } from './workflows-context';

type FilesField = FormField & { control: 'files' };

/** The files of a form that a report is made of. `lacks` says why the run has to wait: nothing, a word for the bar, or an empty one while the files are read. */
export function useFileColumns(workflow: string, files: FilesField[], values: FormValues) {
  const { columns } = useWorkflowsStore();
  const state = useSyncExternalStore(columns.subscribe, () => columns.state);
  const reports = [...new Set(files.map(({ report }) => report).filter(Boolean))];
  const keyOf = (report: string) => `${workflow} ${report}`;
  const chosen = (report: string) => Object.fromEntries(files.filter((field) => field.report === report).flatMap(({ node }) => filesIn(values[node]).slice(0, 1).map((file) => [node, file])));
  const wanted = JSON.stringify(reports.map((report) => [keyOf(report), chosen(report)]));
  useEffect(() => {
    for (const [key, from] of JSON.parse(wanted) as [string, Parameters<ColumnsStore['read']>[1]][]) void columns.read(key, from);
  }, [columns, wanted]);
  const all = reports.flatMap((report) => state[keyOf(report)] ?? []);
  const tables = all.flatMap(({ opened }) => opened?.tables ?? []);
  const missing = tables.flatMap((table) => table.missing);
  return {
    of: ({ report, table }: FilesField) => (report && state[keyOf(report)] ? { id: keyOf(report), table, now: state[keyOf(report)] as FileColumns } : null),
    reading: all.some(({ opened, failed }) => !opened && !failed),
    lacks: missing.map(({ name }) => inSentence(name)).join(', '),
    settle: async () => Object.fromEntries((await Promise.all(reports.map(async (report) => [report, await columns.settle(keyOf(report))] as const))).filter(([, said]) => Object.keys(said).length > 0)),
  };
}

/** What the app takes the columns of one chosen file for. Something is only asked when it cannot be sure. */
export function FileColumnsPart({ id, table: at, now }: { id: string; table: number; now: FileColumns }) {
  const { columns: store } = useWorkflowsStore();
  const { busy, run } = useAction();
  if (now.failed) return at === 0 ? <Note tone="warn" icon={TriangleAlert}>{now.failed}</Note> : null;
  if (!now.opened) return at === 0 ? <p role="status" className="flex items-center gap-2.5 px-1 py-2 text-[13px] text-text-secondary"><Spinner />{t('flow.columns_reading')}</p> : null;
  const table = now.opened.tables[at];
  if (!table?.filled) return null;
  const { ask, missing, roles, columns, from, to } = table;
  const assign = (role: string, column: string) => void run(() => store.assign(id, table.id, { [role]: column }));
  const guess = { session: now.opened.session, table, busy, onAgree: (said: Record<string, string>) => void run(() => store.assign(id, table.id, said)) };
  if (missing.length > 0) {
    const names = missing.map(({ name }) => inSentence(name)).join(', ');
    return (
      <ColumnGuess auto {...guess}>
        <Note tone="warn" icon={TriangleAlert} title={t('flow.columns_unknown', { names })}>
          <p className="text-text-secondary">{t('flow.columns_unknown_text', { names })}</p>
          <div className="mt-2.5 flex flex-col gap-2">{missing.map(({ id: role, name }) => <span key={role} className="flex min-w-0 flex-wrap items-center gap-2.5"><b className="font-medium">{name}</b><ColumnPick needed label={name} columns={columns} value="" disabled={busy} onChange={(column) => assign(role, column)} /></span>)}</div>
        </Note>
      </ColumnGuess>
    );
  }
  const answers = answersOf(now, table);
  const remembering = <Checkbox label={t('report.remember')} checked={now.remember} onChange={(on) => store.remember(id, on)} />;
  const main = roles.findLast(({ needed, column }) => needed && column);
  const found = [main && t('report.found_main', { role: main.name, column: main.column }), from && to && t('report.found_days', { from: tellDay(from), to: tellDay(to) })].filter(Boolean).join(' ');
  return (
    <>
      {ask.map((question, i) => <ColumnQuestion key={question.role} flat question={question} columns={columns} value={answers[question.role] ?? ''} busy={busy} onChange={(column) => store.answer(id, table.id, question.role, column)}>{i === ask.length - 1 && remembering}</ColumnQuestion>)}
      {ask.length === 0 && (
        <div className="flex items-start gap-3 px-1 py-1.5">
          <CircleCheck className="mt-0.5 size-5 shrink-0 text-success" aria-hidden />
          <div className="min-w-0"><b className="block font-semibold">{t('report.found_all')}</b>{found && <p className="text-[13px] leading-[1.6] text-text-secondary [overflow-wrap:anywhere]">{found}</p>}</div>
        </div>
      )}
      <ColumnPairs roles={roles.filter((one) => !ask.some(({ role }) => role === one.id))} columns={columns} busy={busy} onChange={assign}>{ask.length === 0 && remembering}</ColumnPairs>
      {ask.length === 0 && <ColumnGuess {...guess} />}
    </>
  );
}
