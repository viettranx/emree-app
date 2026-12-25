import { Info, Play } from 'lucide-react';
import { useCallback, useRef, useState } from 'react';
import { WorkflowService, type WorkflowView } from '../../../api/localai/internal/api';
import type { Problem } from '../../../api/localai/internal/flow';
import { Button } from '../../../components/button';
import { LoadFailed, Loading } from '../../../components/call-state';
import { Dialog } from '../../../components/dialog';
import { Note } from '../../../components/note';
import { unwrap } from '../../../lib/call';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { useCall } from '../../../lib/use-call';
import { FileField } from '../file-field';
import { FormFieldRow } from '../form-field-row';
import { readField, shownValue, toForm, type FormValues } from '../form-values';
import { leadsTo } from '../wiring';
import { useWorkflows, useWorkflowsStore } from '../workflows-context';
import { must } from '../workflows-store';
import { useEditorStore } from './editor-context';

const NOTHING: FormValues = {};

/** Asks for what the run needs, and starts it. `until`: only as far as this node, so only for what that one needs. */
export function RunDialog({ until, onClose }: { until?: string; onClose: () => void }) {
  const store = useEditorStore();
  const { id } = store.graph;
  // The form comes from the version that was just stored.
  const { state, reload } = useCall(useCallback(async () => must(await unwrap(WorkflowService.Get(id, 0), null)), [id]));
  const cancel = useRef<HTMLButtonElement>(null);
  const title = until ? t('flow.run_until', { name: store.state.drawing.cards[until]?.title ?? '' }) : t('flow.run');
  if (state.status === 'ready') return <Form view={state.data} until={until} title={title} onClose={onClose} />;
  return <Dialog title={title} first={cancel} onClose={onClose} footer={<Button ref={cancel} onClick={onClose}>{t('common.cancel')}</Button>}>{state.status === 'failed' ? <LoadFailed message={state.message} onRetry={() => void reload()} /> : <Loading />}</Dialog>;
}

function Form({ view, until, title, onClose }: { view: WorkflowView; until?: string; title: string; onClose: () => void }) {
  const store = useEditorStore();
  const workflows = useWorkflowsStore();
  const { graph } = store;
  const values = useWorkflows((state) => state.forms[graph.id]) ?? NOTHING;
  const first = useRef<HTMLButtonElement>(null);
  const { busy, run } = useAction();
  const [problems, setProblems] = useState<Problem[]>((view.problems ?? []).filter((one) => !one.warning));
  const fields = (view.form ?? []).filter(({ node }) => !until || leadsTo(graph, node, until)).flatMap((one) => readField(one, store.state.drawing.cards[one.node]?.title ?? '') ?? []);
  const errorOf = (node: string) => problems.find((one) => one.node === node)?.message_vi;
  const others = problems.filter((one) => !one.warning && !fields.some(({ node }) => node === one.node));
  const fill = (node: string, value: unknown) => {
    workflows.fill(graph.id, node, value);
    setProblems((now) => now.filter((one) => one.node !== node));
  };
  const start = () =>
    void run(async () => {
      const answer = await workflows.start(graph.id, { form: toForm(fields, values), ...(until && { until }) });
      if (answer.run) onClose();
      else setProblems(answer.problems);
    });
  return (
    <Dialog wide title={title} text={fields.length ? t('flow.run_text') : t('flow.run_text_none')} first={first} onClose={onClose} footer={<><Button onClick={onClose}>{t('common.cancel')}</Button><Button ref={first} variant="primary" icon={Play} loading={busy} onClick={start}>{t('flow.run')}</Button></>}>
      <div className="flex flex-col gap-4 text-text-primary">
        {others.length > 0 && <Note tone="warn" icon={Info} title={t('flow.repair_here')}>{others.slice(0, 6).map((one, i) => <span key={i} className="block">{one.message_vi}</span>)}</Note>}
        {fields.map((field) => (field.control === 'files' ? <FileField key={field.node} workflow={graph.id} field={field} value={values[field.node]} error={errorOf(field.node)} onChange={(value) => fill(field.node, value)} /> : <FormFieldRow key={field.node} field={field} value={shownValue(field, values)} error={errorOf(field.node)} onChange={(value) => fill(field.node, value)} />))}
      </div>
    </Dialog>
  );
}
