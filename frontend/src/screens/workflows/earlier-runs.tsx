import { Trash2 } from 'lucide-react';
import { useState } from 'react';
import type { RunInfo } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { IconButton } from '../../components/icon-button';
import { formatDuration, formatMoment } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { RunStateIcon } from './node-state-icon';
import { lookOfRun } from './run-look';
import { isActive } from './run-states';
import { useWorkflows, useWorkflowsStore } from './workflows-context';

const FEW = 4;

/** The runs of a workflow, the newest first. Nothing is shown before the first one. */
export function EarlierRuns({ workflow, onOpen }: { workflow: string; onOpen: (run: string) => void }) {
  const runs = useWorkflows((state) => state.runs[workflow]);
  const [all, setAll] = useState(false);
  if (!runs?.length) return null;
  return (
    <Card title={t('flow.earlier')}>
      <ul>{(all ? runs : runs.slice(0, FEW)).map((one) => <RunRow key={one.id} run={one} onOpen={() => onOpen(one.id)} />)}</ul>
      {!all && runs.length > FEW && <Button variant="ghost" size="sm" className="mt-2" onClick={() => setAll(true)}>{t('flow.see_all', { n: String(runs.length) })}</Button>}
    </Card>
  );
}

function RunRow({ run: info, onOpen }: { run: RunInfo; onOpen: () => void }) {
  const { id, workflow, state, created_at, finished_at, progress } = info;
  const store = useWorkflowsStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const at = formatMoment(created_at);
  const took = finished_at ? (Date.parse(finished_at) - Date.parse(created_at)) / 1000 : 0;
  const detail = isActive(state) ? `${Math.floor(progress * 100)}%` : took > 0 ? t('flow.took', { time: formatDuration(took) }) : '';
  const remove = async () => {
    if (await confirm({ title: t('flow.delete_run_title'), text: t('flow.delete_run_text'), confirmLabel: t('flow.delete'), danger: true })) void run(() => store.removeRun(workflow, id));
  };
  return (
    <li className="flex items-center gap-3 border-t border-border py-2.5 first:border-t-0 first:pt-0 last:pb-0">
      <RunStateIcon run={info} />
      <div className="min-w-0 flex-1">
        <b className="block font-semibold tabular-nums">{at}</b>
        <span className="block text-caption text-text-muted">{[t(lookOfRun(info).label), detail].filter(Boolean).join(' · ')}</span>
      </div>
      <Button size="sm" aria-label={t('flow.open_run', { at })} onClick={onOpen}>{t('flow.open')}</Button>
      {!isActive(state) && <IconButton size="sm" icon={Trash2} label={t('flow.delete_run', { at })} disabled={busy} onClick={() => void remove()} />}
    </li>
  );
}
