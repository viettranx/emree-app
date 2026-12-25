import { ChartColumn, FolderOpen } from 'lucide-react';
import { useCallback, useEffectEvent, useState, type ReactNode } from 'react';
import { Button } from '../../components/button';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useAppEvent, type FileDropped } from '../../lib/use-app-event';
import { ColumnsStep } from './columns-step';
import { FileSteps } from './file-steps';
import { PickStep } from './pick-step';
import type { Card, Opened } from './report-api';
import { nextTable } from './report-text';
import { useReportsStore, useSession } from './reports-context';

/** From a template to a report: which file, and which column means what. */
export function FilePage({ template }: { template: Card }) {
  const store = useReportsStore();
  const opened = useSession((state) => state.opened);
  const { busy, run } = useAction();
  const take = useEffectEvent(({ part, files: [file] }: FileDropped) => {
    if (busy || part !== 'report' || !file) return;
    const { token } = file;
    if (!opened) return void run(() => store.take(template, token));
    const next = opened.missing.length === 0 && nextTable(opened.tables);
    if (next) void run(() => store.session.takeMore(next.id, token));
  });
  const dropped = useCallback((file: FileDropped) => take(file), []);
  useAppEvent('file.dropped', dropped);
  const pick = () => void run(() => store.pick(template));
  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader title={template.name} subtitle={template.about} onBack={store.toLibrary} focusTitle />
      {opened ? <Columns key={`${opened.session} ${opened.template.id}`} opened={opened} picking={busy} onPick={pick} /> : <Column at={0}><PickStep template={template} busy={busy} onPick={pick} /></Column>}
    </main>
  );
}

const Column = ({ at, children }: { at: number; children: ReactNode }) => (
  <div className="min-h-0 flex-1 overflow-y-auto p-5"><div className="mx-auto flex max-w-[760px] flex-col gap-4"><FileSteps at={at} />{children}</div></div>
);

function Columns({ opened, picking, onPick }: { opened: Opened; picking: boolean; onPick: () => void }) {
  const store = useReportsStore();
  const { session } = store;
  const { busy: working, run } = useAction();
  const [said, setSaid] = useState<Record<string, string>>({});
  const [remember, setRemember] = useState(true);
  const busy = picking || working;
  const { ask, missing, ready } = opened;
  // The likelier column is chosen already, so mostly one press is enough.
  const answers = Object.fromEntries(ask.map(({ role, choices }) => [role, said[role] ?? choices.find(({ best }) => best)?.column ?? '']));
  const make = () => void run(async () => {
    if (ask.length > 0) await session.assign(answers, remember);
    if (session.state.opened?.ready) store.toReport();
  });
  return (
    <>
      <Column at={1}>
        <ColumnsStep
          opened={opened}
          busy={busy}
          answers={answers}
          remember={remember}
          onRemember={setRemember}
          onAnswer={(role, column) => setSaid({ ...said, [role]: column })}
          onAssign={(role, column) => void run(() => session.assign({ [role]: column }, remember))}
          onAgree={(columns) => void run(() => session.assign(columns, remember))}
          onPick={onPick}
          more={{
            onPick: (table) => void run(() => session.pickMore(table)),
            onDrop: (table) => void run(() => session.dropMore(table)),
            onAssign: (table, role, column) => void run(() => session.assign({ [role]: column }, remember, table)),
            onAgree: (table, columns) => void run(() => session.assign(columns, remember, table)),
          }}
          onInstead={(template) => void run(() => store.switchTo(template))}
        />
      </Column>
      <div className="flex min-h-14 shrink-0 items-center gap-2 border-t border-border px-4 py-2">
        <Button variant="ghost" onClick={store.toLibrary}>{t('common.back')}</Button>
        <span className="flex-1" />
        {missing.length > 0
          ? <Button icon={FolderOpen} loading={picking} disabled={busy} onClick={onPick}>{t('report.pick_other')}</Button>
          : <Button variant="primary" icon={ChartColumn} loading={working} disabled={busy || (ask.length > 0 ? Object.values(answers).includes('') : !ready)} onClick={make}>{t('report.make')}</Button>}
      </div>
    </>
  );
}
