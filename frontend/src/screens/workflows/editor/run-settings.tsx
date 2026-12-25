import { RefreshCw } from 'lucide-react';
import type { Manifest } from '../../../api/localai/internal/flow';
import { Fold } from '../../../components/fold';
import { NumberField } from '../../../components/number-field';
import { Select } from '../../../components/select';
import { Switch } from '../../../components/switch';
import { TextField } from '../../../components/text-field';
import { t } from '../../../lib/translate';
import type { GraphNode, RunPolicy } from '../graph';
import { setRun, USUAL_RUN } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';

const ON_ERROR = ['skip', 'stop', 'value', 'branch'] as const;

/** What happens while a node runs: how often it tries, and what follows from an error. */
export function RunSettings({ node, manifest }: { node: GraphNode; manifest: Manifest }) {
  const store = useEditorStore();
  const wrong = useEditor((state) => state.problems.some((one) => one.node === node.id && one.code === 'policy_invalid'));
  const run: RunPolicy = node.run ?? USUAL_RUN;
  const set = (change: Partial<RunPolicy>) => {
    const next = { ...run, ...change };
    for (const key of ['pause_s', 'timeout_s', 'on_error', 'value', 'always'] as const) if (!next[key]) delete next[key];
    store.edit((graph) => setRun(graph, node.id, next), `${node.id}:run`);
  };
  const onError = ON_ERROR.find((one) => one === run.on_error) ?? 'skip';
  const outputs = manifest.outputs ?? [];
  const choose = (way: (typeof ON_ERROR)[number]) => set({ on_error: way === 'skip' ? undefined : way, value: way === 'value' ? Object.fromEntries(outputs.map(({ id, kind }) => [id, kind === 'number' ? 0 : kind === 'bool' ? false : ''])) : undefined });
  return (
    <Fold title={t('flow.when_running')} icon={RefreshCw} needed={wrong}>
      <Select label={t('flow.retries')} value={String(run.retry)} options={[0, 1, 2, 3].map((n) => ({ value: String(n), label: n ? t('flow.retry_n', { n: String(n) }) : t('flow.retry_none') }))} onChange={(n) => set({ retry: Number(n) })} />
      {run.retry > 0 && <NumberField label={t('flow.pause')} unit={t('flow.seconds')} value={run.pause_s} placeholder="0" least={0} most={600} whole onChange={(pause_s) => set({ pause_s })} />}
      <Select label={t('flow.on_error')} value={onError} options={ON_ERROR.map((one) => ({ value: one, label: t(`flow.error_${one}`) }))} onChange={choose} />
      {onError === 'value' && outputs.map(({ id, title_vi }) => <TextField key={id} label={t('flow.instead', { name: title_vi })} value={String(run.value?.[id] ?? '')} onChange={(text) => set({ value: { ...run.value, [id]: outputs.find((one) => one.id === id)?.kind === 'number' && text.trim() && Number.isFinite(Number(text)) ? Number(text) : text } })} />)}
      <NumberField label={t('flow.timeout')} unit={t('flow.minutes')} value={run.timeout_s === undefined ? undefined : run.timeout_s / 60} placeholder={t('flow.no_limit')} least={0} most={1440} onChange={(minutes) => set({ timeout_s: minutes === undefined ? undefined : Math.round(minutes * 60) })} />
      <div className="flex items-center gap-3"><span className="min-w-0 flex-1 text-[13px] font-medium text-text-secondary">{t('flow.always')}</span><Switch label={t('flow.always')} checked={run.always === true} onChange={(always) => set({ always })} /></div>
    </Fold>
  );
}
