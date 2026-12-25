import { Eye, Info } from 'lucide-react';
import { useCallback, useState } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { NodeState, Value } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Card } from '../../components/card';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import type { Graph, Manifests } from './graph';
import { sourcesOfFile, type Source } from './result-sources';
import { hasOutput, lookOfNode } from './run-look';
import { arePictures, filesOf, isPictured } from './value-parts';
import { ValueView } from './value-view';

type Props = { run: string; node: string; name: string; graph: Graph; manifests: Manifests; state: NodeState | undefined; /** The run still goes on. */ active: boolean };

/** One result of a run. Until it is there, the steps above say how far it is. */
export function ResultCard({ run, node, name, graph, manifests, state, active }: Props) {
  if (!hasOutput(state?.state)) {
    if (active || !state) return null;
    return <Card title={name}><p className="flex items-center gap-2 text-[13px] text-text-secondary"><Info className="size-4 shrink-0" aria-hidden />{t('flow.no_result', { state: t(lookOfNode(state.state).label) })}</p></Card>;
  }
  return <Card title={name}><Outputs run={run} node={node} sources={sourcesOfFile(graph, manifests, node)} /></Card>;
}

/** Everything a node gave, by port. */
export function Outputs({ run, node, sources = [], titles = {}, only }: { run: string; node: string; sources?: Source[]; titles?: Record<string, string>; /** One port instead of all. */ only?: string }) {
  const { state, reload } = useCall(useCallback(() => unwrap<{ [_ in string]?: Value }>(WorkflowService.Outputs(run, node), {}), [run, node]));
  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={() => void reload()} />;
  const ports = Object.entries(state.data).flatMap(([port, value]) => (value && (!only || only === port) ? [{ port, value }] : []));
  return (
    <div className="flex flex-col gap-4">
      {ports.map(({ port, value }) => (
        <div key={port}>
          {ports.length > 1 && <h4 className="mb-1.5 text-[13px] font-medium text-text-secondary">{titles[port] ?? port}</h4>}
          <ValueView value={value} place={{ run, node, port }} />
          {filesOf(value).length > 0 && !isPictured(value) && !arePictures(value) && sources.length > 0 && <Preview run={run} sources={sources} />}
        </div>
      ))}
    </div>
  );
}

function Preview({ run, sources }: { run: string; sources: Source[] }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-3">
      <Button size="sm" variant="ghost" icon={Eye} aria-expanded={open} onClick={() => setOpen(!open)}>{t(open ? 'flow.preview_hide' : 'flow.preview')}</Button>
      {open && <div className="mt-2 flex flex-col gap-4 rounded-xl border border-border px-4 py-3">{sources.map((source) => <SourceView key={`${source.node}.${source.out}`} run={run} source={source} />)}</div>}
    </div>
  );
}

function SourceView({ run, source: { node, out } }: { run: string; source: Source }) {
  const { state, reload } = useCall(useCallback(async () => (await unwrap<{ [_ in string]?: Value }>(WorkflowService.Outputs(run, node), {}))[out], [run, node, out]));
  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={() => void reload()} />;
  return state.data ? <ValueView value={state.data} /> : null;
}
