import type { NodeState, RunInfo, RunView } from '../../api/localai/internal/flow';
import type { WorkflowNodeMoved, WorkflowRunMoved } from '../../lib/use-app-event';

/** States of a run that somebody or something still works on. */
const ACTIVE = new Set(['queued', 'running', 'waiting_confirm']);
export const isActive = (state: string) => ACTIVE.has(state);
/** A run Resume goes on with: one that was cut off, or one of which something failed. */
export const canResume = ({ state, code }: { state: string; code?: string }) => state === 'interrupted' || state === 'failed' || (state === 'done' && !!code);

/** Brings a run up to date with an event. The rest of it is loaded when its state is another one. */
export const runMoved = <T extends RunInfo | RunView>(run: T, { state, code, progress }: WorkflowRunMoved): T => ({ ...run, state, code, progress, ...(isActive(state) && { message_vi: undefined, finished_at: undefined }) });

export function nodeMoved(view: RunView, { node, state, reason, items, done, failed }: WorkflowNodeMoved): RunView {
  const next: NodeState = { node, state, items, done, failed, ...(reason && { reason }) };
  const known = view.nodes.some((one) => one.node === node);
  return { ...view, nodes: known ? view.nodes.map((one) => (one.node === node ? next : one)) : [...view.nodes, next] };
}
