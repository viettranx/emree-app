import { Sparkles } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import * as ReportsService from '../../api/localai/internal/api/reportsservice';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { Spinner } from '../../components/spinner';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { ColumnPick } from './column-pick';
import type { Guessed, TableNeed } from './report-api';

const NAMED = 4; // columns the offer names

type Props = {
  session: string;
  table: TableNeed;
  busy: boolean;
  /** Asks by itself, because the report cannot be made without an answer. Otherwise a button offers it. */
  auto?: boolean;
  onAgree: (columns: Record<string, string>) => void;
  /** Shown as long as there is nothing to agree to. */
  children?: ReactNode;
};

/** What the model in the computer thinks columns with unusual names are. It counts only once the person agrees. */
export function ColumnGuess(props: Props) {
  const { session, table } = props;
  // Anything that changes about the columns begins it anew.
  return <Guess key={[session, table.id, ...table.roles.map(({ column }) => column), JSON.stringify(table.said)].join(' ')} {...props} />;
}

function Guess({ session, table: { id, roles, missing, said, unknown, columns }, busy, auto = false, onAgree, children }: Props) {
  const [guessed, setGuessed] = useState<Guessed[] | null>(null);
  const [asking, setAsking] = useState(auto);
  const { busy: waiting, run } = useAction();
  useEffect(() => {
    if (!auto) return;
    let gone = false;
    // Nobody asked for it: when it fails, the person chooses as ever.
    unwrap(ReportsService.Guess(session, id), []).then((list) => !gone && list && setGuessed(list), () => {}).finally(() => !gone && setAsking(false));
    return () => void (gone = true);
  }, [auto, session, id]);

  if (guessed && guessed.length > 0) return <Agree guessed={guessed} missing={missing} columns={columns} busy={busy} onAgree={onAgree} onLeave={() => setGuessed([])} />;
  const open = unknown.length > 0 && roles.some((role) => !role.column && !(role.id in said));
  const ask = () => void run(async () => setGuessed(await unwrap(ReportsService.Guess(session, id), [])));
  return (
    <>
      {asking || waiting
        ? <p role="status" className="flex items-center gap-2.5 px-1 text-[13px] text-text-secondary"><Spinner />{t('report.guess_asking')}</p>
        : open && (guessed
          ? <p role="status" className="px-1 text-[13px] text-text-secondary">{t('report.guess_none')}</p>
          : <Note tone="muted" icon={Sparkles} action={<Button size="sm" disabled={busy} onClick={ask}>{t('report.guess_ask')}</Button>}><span className="[overflow-wrap:anywhere]">{t('report.guess_offer', { n: String(unknown.length), columns: unknown.slice(0, NAMED).join(', ') + (unknown.length > NAMED ? '…' : '') })}</span></Note>)}
      {children}
    </>
  );
}

type AgreeProps = Pick<TableNeed, 'missing' | 'columns'> & { guessed: Guessed[]; busy: boolean; onAgree: Props['onAgree']; onLeave: () => void };

function Agree({ guessed, missing, columns, busy, onAgree, onLeave }: AgreeProps) {
  const [picks, setPicks] = useState<Record<string, string>>(() => Object.fromEntries(guessed.map(({ role, column }) => [role, column])));
  // What is needed and was not guessed stands here too, to be chosen in the same place.
  const rows = [...missing.filter(({ id }) => !guessed.some(({ role }) => role === id)), ...guessed.map(({ role, name }) => ({ id: role, name }))];
  // A column means one thing.
  const pick = (role: string, column: string) => setPicks({ ...Object.fromEntries(Object.entries(picks).filter(([, one]) => one !== column)), [role]: column });
  const agreed = Object.fromEntries(Object.entries(picks).filter(([, column]) => column));
  return (
    <section aria-label={t('report.guess_title')} className="flex flex-col gap-3.5 rounded-[var(--radius-panel)] border border-accent/40 bg-accent/5 p-4">
      <div className="flex items-start gap-2.5">
        <Sparkles className="mt-1 size-4 shrink-0 text-accent" aria-hidden />
        <div className="min-w-0">
          <h2 className="text-[15px] font-semibold">{t('report.guess_title')}</h2>
          <p className="text-[13px] text-text-secondary">{t('report.guess_text')}</p>
        </div>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)_minmax(0,1fr)] items-center gap-x-5 gap-y-1.5 text-[13px] [overflow-wrap:anywhere]">
        {rows.map(({ id, name }) => {
          const sample = columns.find((column) => column.name === picks[id])?.samples.find(Boolean) ?? '';
          return (
            <div key={id} role="group" aria-label={name} className="contents">
              <span className="font-medium">{name}</span>
              <ColumnPick wide needed={missing.some((one) => one.id === id)} label={name} columns={columns} value={picks[id] ?? ''} disabled={busy} onChange={(column) => pick(id, column)} />
              <span className="truncate text-text-secondary" title={sample}>{sample}</span>
            </div>
          );
        })}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="primary" disabled={busy || Object.keys(agreed).length === 0} onClick={() => onAgree(agreed)}>{t('report.guess_yes')}</Button>
        <Button variant="ghost" disabled={busy} onClick={onLeave}>{t('report.guess_no')}</Button>
      </div>
    </section>
  );
}
