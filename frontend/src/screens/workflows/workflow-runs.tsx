import type { RunInfo } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { ProgressBar } from '../../components/progress-bar';
import { t } from '../../lib/translate';
import { RunStateIcon } from './node-state-icon';
import { lookOfRun } from './run-look';
import { useWorkflows } from './workflows-context';

/** Runs that are not over, as lines in a list of other work. */
export function WorkflowRuns({ runs, onOpen }: { runs: RunInfo[]; onOpen: (workflow: string, run: string) => void }) {
  const list = useWorkflows((state) => state.list);
  const nameOf = (id: string) => (list.status === 'ready' && list.data.find((one) => one.id === id)?.name) || t('flow.title');
  return runs.map((run) => {
    const name = nameOf(run.workflow);
    const percent = Math.floor(run.progress * 100);
    return (
      <li key={run.id} className="flex items-center gap-3 border-t border-border py-3 first:border-t-0 first:pt-0 last:pb-0">
        <RunStateIcon run={run} />
        <div className="min-w-0 flex-1">
          <b className="block font-semibold [overflow-wrap:anywhere]">{name}</b>
          <div className="my-1.5"><ProgressBar label={name} percent={run.state === 'running' && percent === 0 ? null : percent} resting={run.state !== 'running'} /></div>
          <span className="block text-caption text-text-secondary">{t(lookOfRun(run).label)}</span>
        </div>
        <Button size="sm" aria-label={t('flow.use_name', { name })} onClick={() => onOpen(run.workflow, run.id)}>{t('flow.open')}</Button>
      </li>
    );
  });
}
