import { Pin, PinOff } from 'lucide-react';
import { WorkflowService } from '../../../api/localai/internal/api';
import { Button } from '../../../components/button';
import { unwrap } from '../../../lib/call';
import { formatMoment } from '../../../lib/format';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { NodeStateIcon } from '../node-state-icon';
import { Outputs } from '../result-card';
import { sourcesOfFile } from '../result-sources';
import { hasOutput, lookOfNode } from '../run-look';
import { useWorkflows } from '../workflows-context';
import type { Card } from './cards';
import { useEditor, useEditorStore, useNodeState } from './editor-context';

/** What a node gave in the run that is shown. A pinned result is used again instead of running the node. */
export function ResultTab({ card }: { card: Card }) {
  const store = useEditorStore();
  const { busy, run: act } = useAction();
  const run = useEditor((state) => state.run);
  const view = useWorkflows((state) => (run ? state.views[run] : undefined));
  const state = useNodeState(card.id);
  const pinned = useEditor((all) => all.pinned.includes(card.id));
  const errors = view?.errors.filter((one) => one.node === card.id) ?? [];
  const { pinned: pins } = store.state;
  const pin = () =>
    void act(async () => {
      if (!run) return;
      await unwrap(WorkflowService.Pin(run, card.id), false);
      store.setPinned([...pins, card.id]);
    }, t('flow.pinned_ok'));
  const unpin = () =>
    void act(async () => {
      await unwrap(WorkflowService.Unpin(store.graph.id, card.id), false);
      store.setPinned(pins.filter((id) => id !== card.id));
    }, t('flow.unpinned_ok'));
  const unpinButton = pinned && <Button size="sm" icon={PinOff} loading={busy} onClick={unpin}>{t('flow.unpin')}</Button>;
  if (!run || !view || !state) return <div className="flex flex-col items-start gap-3 text-[13px] text-text-secondary"><p>{t('flow.no_result_yet')}</p>{unpinButton}</div>;
  return (
    <div className="flex flex-col gap-3.5">
      <div className="flex items-center gap-2.5">
        <NodeStateIcon state={state} />
        <div className="min-w-0 flex-1"><b className="block text-[13.5px] font-semibold">{t(lookOfNode(state.state).label)}</b><span className="block text-caption text-text-muted">{t('flow.started_at', { at: formatMoment(view.created_at) })}</span></div>
        {!pinned && (state.state === 'done' || state.state === 'cached') && <Button size="sm" icon={Pin} loading={busy} data-tip={t('flow.pin_tip')} onClick={pin}>{t('flow.pin')}</Button>}
        {unpinButton}
      </div>
      {errors.map((one) => <p key={one.item} role="alert" className="rounded-xl border border-error/35 bg-error/10 px-3 py-2 text-[13px] [overflow-wrap:anywhere]">{one.item > 0 && `${t('flow.nth', { n: String(one.item + 1) })}: `}{one.message_vi}</p>)}
      {hasOutput(state.state) && <Outputs key={`${run}:${state.done}`} run={run} node={card.id} sources={sourcesOfFile(store.graph, store.manifests, card.id)} titles={Object.fromEntries(card.outputs.map(({ id, title }) => [id, title]))} />}
    </div>
  );
}
