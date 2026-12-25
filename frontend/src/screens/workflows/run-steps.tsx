import { TriangleAlert } from 'lucide-react';
import type { ItemError, NodeState, RunView } from '../../api/localai/internal/flow';
import { Card } from '../../components/card';
import { Fold } from '../../components/fold';
import { ProgressBar } from '../../components/progress-bar';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { manifestOf, titleOf, type Graph, type GraphNode, type Manifests } from './graph';
import { groupOf, iconOf } from './looks';
import { isClip, tellWork, useWorkOf } from './live-work';
import { NodeStateIcon } from './node-state-icon';
import { inOrder } from './result-sources';
import { isPartial, lookOfNode, tellItems } from './run-look';
import { isActive } from './run-states';
import { useWorkflows } from './workflows-context';

/** Every step of a run in the order of the work, with what it is doing. Steps that only hand something in or out say nothing new. */
export function RunSteps({ graph, manifests, view }: { graph: Graph; manifests: Manifests; view: RunView }) {
  const steps = inOrder(graph).flatMap((node) => {
    const state = view.nodes.find((one) => one.node === node.id);
    const can = manifestOf(node, manifests)?.can;
    return state && !can?.form && !can?.result ? [{ node, state }] : [];
  });
  if (steps.length === 0) return null;
  const rows = <ol className="flex flex-col">{steps.map(({ node, state }) => <StepRow key={node.id} run={view.id} node={node} state={state} manifests={manifests} />)}</ol>;
  if (isActive(view.state) || view.state === 'interrupted') return <div className="mt-3.5 border-t border-border pt-1.5">{rows}</div>;
  return <div className="mt-3.5"><Fold title={t('flow.steps', { n: String(steps.length) })}>{rows}</Fold></div>;
}

function StepRow({ run, node, state, manifests }: { run: string; node: GraphNode; state: NodeState; manifests: Manifests }) {
  const fraction = useWorkflows((all) => all.fractions[run]?.[node.id]) ?? 0;
  const manifest = manifestOf(node, manifests);
  const work = useWorkOf(run, node.id);
  const Icon = iconOf(manifest?.icon);
  const running = state.state === 'running';
  const title = titleOf(node, manifests);
  const detail = [t(isPartial(state) ? 'flow.run_partial' : lookOfNode(state.state).label), tellItems(state)].filter(Boolean).join(' · ');
  return (
    <li aria-current={running ? 'step' : undefined} className={cn('flex items-center gap-3 border-t border-border py-2 first:border-t-0', state.state === 'waiting' && 'text-text-muted')}>
      <span className={cn('grid size-7 shrink-0 place-items-center rounded-lg', groupOf(manifest?.group).tile)}><Icon className="size-3.5" aria-hidden /></span>
      <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <span className={cn('block text-[13.5px]', running && 'font-semibold')}>{title}</span>
        {running && <div className="mt-1.5 flex items-center gap-3"><div className="min-w-0 flex-1"><ProgressBar label={title} percent={fraction > 0 ? Math.floor(fraction * 100) : null} /></div>{fraction > 0 && <span className="w-9 text-right text-caption tabular-nums text-text-secondary">{Math.floor(fraction * 100)}%</span>}</div>}
        {!running && state.state !== 'waiting' && <span className="block text-caption text-text-muted">{detail}</span>}
        {running && (work || tellItems(state)) && <span className="block text-caption text-text-muted">{work && manifest?.can.pictures ? tellWork(work, state, manifest.can.pictures, isClip(manifest)) : tellItems(state)}</span>}
      </div>
      <NodeStateIcon state={state} />
    </li>
  );
}

const MOST = 30;

/** What went wrong, by step and thing. */
export function RunErrors({ errors, nameOf }: { errors: ItemError[]; nameOf: (node: string) => string }) {
  return (
    <Card title={t('flow.errors')} icon={TriangleAlert}>
      <ul className="flex flex-col gap-2.5 text-[13px]">
        {errors.slice(0, MOST).map((one) => (
          <li key={`${one.node}:${one.item}`} className="border-t border-border pt-2.5 first:border-t-0 first:pt-0 [overflow-wrap:anywhere]">
            <b className="font-semibold">{one.item > 0 ? t('flow.error_item', { name: nameOf(one.node), n: String(one.item + 1) }) : nameOf(one.node)}</b>
            <span className="block text-text-secondary">{one.message_vi}</span>
          </li>
        ))}
      </ul>
      {errors.length > MOST && <p className="mt-2.5 text-caption text-text-muted">{t('flow.more_errors', { n: String(errors.length - MOST) })}</p>}
    </Card>
  );
}
