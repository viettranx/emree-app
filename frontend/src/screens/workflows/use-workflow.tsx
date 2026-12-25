import { useCallback, useEffect, type ReactNode } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import { LoadFailed, Loading } from '../../components/call-state';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import { EarlierRuns } from './earlier-runs';
import { FormPage } from './form-page';
import { RunPage } from './run-page';
import { isActive } from './run-states';
import { useNodeKinds, useWorkflows, useWorkflowsStore } from './workflows-context';
import { must } from './workflows-store';

type Props = {
  id: string;
  /** undefined: whatever is going on; null: a new run. */
  run: string | null | undefined;
  tabs: ReactNode;
  onBack: () => void;
  onRun: (run: string | null) => void;
};

/** The page of one workflow for the people who only use it. */
export function UseWorkflow({ id, run, tabs, onBack, onRun }: Props) {
  const store = useWorkflowsStore();
  const load = useCallback(async () => must(await unwrap(WorkflowService.Get(id, 0), null)), [id]);
  const { state, reload } = useCall(load);
  const kinds = useNodeKinds();
  const runs = useWorkflows((all) => all.runs[id]);
  useEffect(() => void store.loadRuns(id), [store, id]);
  const working = runs?.find((one) => isActive(one.state));
  const shown = run === undefined ? (working?.id ?? null) : run;
  const view = state.status === 'ready' ? state.data : null;
  const failed = state.status === 'failed' ? state : kinds.status === 'failed' ? kinds : null;
  const again = () => void Promise.all([reload(), store.loadNodes()]);
  return (
    <main className={`${PANEL} relative flex-1`}>
      <PageHeader title={view?.graph?.name ?? t('flow.title')} subtitle={view?.graph?.about} onBack={onBack} focusTitle actions={tabs} />
      {failed && <div className="p-5"><LoadFailed message={failed.message} onRetry={again} /></div>}
      {!failed && (!view || kinds.status !== 'ready') && <div className="p-5"><Loading /></div>}
      {view && kinds.status === 'ready' && (
        shown
          ? <RunPage key={shown} workflow={id} run={shown} manifests={kinds.data} onNew={() => onRun(null)} />
          : <FormPage view={view} manifests={kinds.data} working={working?.id} onRun={onRun}><EarlierRuns workflow={id} onOpen={onRun} /></FormPage>
      )}
    </main>
  );
}

/** The column of cards and the bar below it with what can be done. */
export function UseColumn({ children, bar }: { children: ReactNode; bar: ReactNode }) {
  return (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto p-5"><div className="mx-auto flex max-w-[760px] flex-col gap-4">{children}</div></div>
      <div className="flex min-h-14 shrink-0 items-center justify-end gap-2 border-t border-border px-4 py-2">{bar}</div>
    </>
  );
}
