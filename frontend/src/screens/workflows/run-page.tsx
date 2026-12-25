import { CircleStop, Fan, Play, Plus, RotateCcw } from 'lucide-react';
import { useCallback, useEffect } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { RunView } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Card } from '../../components/card';
import { FailureCard } from '../../components/failure-card';
import { FFmpegCard } from '../../components/ffmpeg-card';
import { ProgressBar } from '../../components/progress-bar';
import { unwrap } from '../../lib/call';
import { formatMoment } from '../../lib/format';
import { useSetting } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useCall } from '../../lib/use-call';
import { PictureReader } from '../models/picture-reader';
import type { Manifests } from './graph';
import { readGraph, titleOf } from './graph';
import { RunStateIcon } from './node-state-icon';
import { LiveCard } from './live-work';
import { ReadingCard } from './reading-card';
import { QuestionCard } from './question-card';
import { ResultCard } from './result-card';
import { goalsOf } from './result-sources';
import { hasOutput, lookOfRun } from './run-look';
import { canResume, isActive } from './run-states';
import { RunErrors, RunSteps } from './run-steps';
import { UseColumn } from './use-workflow';
import { useWorkflows, useWorkflowsStore } from './workflows-context';
import { must } from './workflows-store';

type Props = { workflow: string; run: string; manifests: Manifests; onNew: () => void };

/** One run: how far it is, what it wants to know, what came out and what went wrong. */
export function RunPage({ workflow, run: id, manifests, onNew }: Props) {
  const store = useWorkflowsStore();
  const { state: loaded, reload } = useCall(useCallback(() => store.loadView(id), [store, id]));
  const view = useWorkflows((state) => state.views[id]);
  if (!view) return <div className="p-5">{loaded.status === 'failed' ? <LoadFailed message={loaded.message} onRetry={() => void reload()} /> : <Loading />}</div>;
  return <Shown key={view.rev} workflow={workflow} view={view} manifests={manifests} onNew={onNew} />;
}

/** The names of the nodes are those of the version that ran, which may have been changed since. */
function Shown({ workflow, view, manifests, onNew }: { workflow: string; view: RunView; manifests: Manifests; onNew: () => void }) {
  const { id, rev, state, created_at, progress, options } = view;
  const store = useWorkflowsStore();
  const { state: version, reload } = useCall(useCallback(async () => must(await unwrap(WorkflowService.Get(workflow, rev), null)), [workflow, rev]));
  const questions = useWorkflows((all) => all.questions).filter((one) => one.run === id);
  const { busy, run } = useAction();
  const goOn = useCallback(() => void store.resume(id).catch(() => {}), [store, id]); // the button that tries again stays when this fails
  const cool = useSetting('power.cool_runs') === true;
  useEffect(() => {
    if (state === 'waiting_confirm') void store.loadQuestions();
  }, [store, state]);
  if (version.status === 'failed') return <div className="p-5"><LoadFailed message={version.message} onRetry={() => void reload()} /></div>;
  if (version.status === 'loading') return <div className="p-5"><Loading /></div>;

  const graph = readGraph(version.data.graph);
  const active = isActive(state);
  const stateOf = (node: string) => view.nodes.find((one) => one.node === node);
  // A run that did not get to its end has said why above; empty results would only repeat it.
  const cutOff = !active && state !== 'done';
  const goals = goalsOf(graph, manifests, version.data.results ?? [], options?.until).filter((node) => !cutOff || hasOutput(stateOf(node)?.state));
  const again = canResume(view);
  const nameOf = (node: string) => {
    const known = graph.nodes.find((one) => one.id === node);
    return known ? titleOf(known, manifests) : node;
  };
  return (
    <UseColumn
      bar={
        <>
          {active && <Button icon={CircleStop} loading={busy} onClick={() => void run(() => store.cancel(id))}>{t('flow.stop')}</Button>}
          {again && <Button variant="primary" icon={state === 'interrupted' ? Play : RotateCcw} loading={busy} onClick={() => void run(() => store.resume(id))}>{t(state === 'interrupted' ? 'flow.go_on' : 'flow.retry')}</Button>}
          {!active && <Button variant={again ? 'secondary' : 'primary'} icon={Plus} onClick={onNew}>{t('flow.new_run')}</Button>}
        </>
      }
    >
      {questions.map((one) => <QuestionCard key={`${one.node}:${one.item}`} question={one} title={nameOf(one.node)} />)}
      <Card>
        <div className="flex items-center gap-3">
          <RunStateIcon run={view} />
          <div className="min-w-0 flex-1">
            <b className="block font-semibold">{t(lookOfRun(view).label)}</b>
            <span className="block text-caption tabular-nums text-text-muted">{t('flow.started_at', { at: formatMoment(created_at) })}</span>
          </div>
          {active && <b className="text-[13px] tabular-nums">{Math.floor(progress * 100)}%</b>}
        </div>
        {active && <div className="mt-3"><ProgressBar label={t('flow.progress')} percent={state === 'running' && progress === 0 ? null : Math.floor(progress * 100)} resting={state === 'waiting_confirm'} /></div>}
        {state === 'running' && cool && <p className="mt-2.5 flex items-center gap-1.5 text-caption text-text-muted"><Fan className="size-3.5 shrink-0" aria-hidden />{t('flow.cool')}</p>}
        <RunSteps graph={graph} manifests={manifests} view={view} />
      </Card>
      {(view.code === 'file_scanned' || view.errors.some(({ code }) => code === 'file_scanned')) && <PictureReader title={t('reader.needed_scan')} />}
      <LiveCard graph={graph} manifests={manifests} view={view} />
      <ReadingCard graph={graph} view={view} />
      {state === 'failed' && (view.code === 'sound_no_decoder' ? <FFmpegCard onReady={goOn} /> : <FailureCard code={view.code ?? ''} again={t('flow.retry')} other={{ title: t('flow.run_failed'), text: view.message_vi ?? t('error.unexpected') }} />)}
      {goals.map((node) => <ResultCard key={node} run={id} node={node} graph={graph} manifests={manifests} name={version.data.results?.find((one) => one.node === node)?.name || nameOf(node)} state={stateOf(node)} active={active} />)}
      {view.errors.length > 0 && <RunErrors errors={view.errors} nameOf={nameOf} />}
    </UseColumn>
  );
}
