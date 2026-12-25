import { Info, Play, TriangleAlert, UserRound } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import type { WorkflowView } from '../../api/localai/internal/api';
import type { Problem } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { SettingRow } from '../../components/setting-row';
import { Switch } from '../../components/switch';
import { isPicture } from '../../components/file-thumb';
import { useSettings } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { PictureReader, usePictureReader } from '../models/picture-reader';
import { FileColumnsPart, useFileColumns } from './file-columns';
import { FileField } from './file-field';
import { FormFieldRow } from './form-field-row';
import { filesIn, readField, shownValue, toForm, type FormField, type FormValues } from './form-values';
import { readGraph, titleOf, type Manifests } from './graph';
import { needsOf, PictureNeedNotes, useMissingNeeds } from './picture-needs';
import { UseColumn } from './use-workflow';
import { useWorkflows, useWorkflowsStore } from './workflows-context';

type Props = { view: WorkflowView; manifests: Manifests; /** A run that goes on right now. */ working?: string; onRun: (run: string) => void; children: ReactNode };

const NOTHING: FormValues = {};

/** The questions of a workflow before it starts: the files first, then everything else. */
export function FormPage({ view, manifests, working, onRun, children }: Props) {
  const store = useWorkflowsStore();
  const graph = readGraph(view.graph);
  const values = useWorkflows((state) => state.forms[graph.id]) ?? NOTHING;
  const { busy, run } = useAction();
  const [problems, setProblems] = useState<Problem[]>([]);
  const fields = (view.form ?? []).flatMap((one) => {
    const node = graph.nodes.find(({ id }) => id === one.node);
    return readField(one, node ? titleOf(node, manifests) : '') ?? [];
  });
  const files = fields.filter((field): field is FormField & { control: 'files' } => field.control === 'files');
  const others = fields.filter(({ control }) => control !== 'files');
  // What the graph lacks can only be repaired in the editor; what the form lacks, here.
  const repairs = (view.problems ?? []).filter((one) => !one.warning);
  const reader = usePictureReader();
  const photosIn = (node: string) => filesIn(values[node]).filter(({ name }) => isPicture(name)).length;
  const waits = !!reader && files.some((field) => field.photos && photosIn(field.node) > 0);
  const sheets = useFileColumns(graph.id, files, values);
  const wanted = needsOf(graph.nodes.map(({ type }) => type), manifests);
  const missing = useMissingNeeds(wanted);
  const ownPhotos = fields.some(({ node }) => graph.nodes.some(({ id, type }) => id === node && type.startsWith('in.image')));
  const errorOf = (node: string) => problems.find((one) => one.node === node)?.message_vi;
  const elsewhere = problems.filter((one) => !one.warning && !fields.some(({ node }) => node === one.node));
  const fill = (node: string, value: unknown) => {
    store.fill(graph.id, node, value);
    setProblems((now) => now.filter((one) => one.node !== node));
  };
  const start = () =>
    void run(async () => {
      const answer = await store.start(graph.id, { form: { ...toForm(fields, values), ...(await sheets.settle()) } });
      setProblems(answer.run ? [] : answer.problems);
      if (answer.run) onRun(answer.run);
    });
  return (
    <UseColumn
      bar={
        <>
          {working && <><p className="min-w-0 flex-1 text-caption text-text-secondary">{t('flow.one_works')}</p><Button onClick={() => onRun(working)}>{t('flow.see_run')}</Button></>}
          {waits && !working && reader.state !== 'locked' && <p className="min-w-0 flex-1 text-caption text-text-secondary">{t(reader.state === 'moving' ? 'reader.wait_moving' : 'reader.wait')}</p>}
          {sheets.lacks && !working && <p className="min-w-0 flex-1 text-caption text-text-secondary">{t('flow.columns_first', { names: sheets.lacks })}</p>}
          <Button variant="primary" icon={Play} loading={busy} disabled={repairs.length > 0 || waits || missing.length > 0 || sheets.reading || !!sheets.lacks} onClick={start}>{t('flow.run')}</Button>
        </>
      }
    >
      {[...repairs, ...elsewhere].length > 0 && (
        <Note tone="warn" icon={TriangleAlert} title={t('flow.repair_first')}>{[...repairs, ...elsewhere].slice(0, 5).map((one, i) => <span key={i} className="block">{one.message_vi}</span>)}</Note>
      )}
      <PictureNeedNotes missing={missing} />
      {files.map((field) => {
        const sheet = sheets.of(field);
        return (
          <FileField key={field.node} workflow={graph.id} field={field} value={values[field.node]} error={errorOf(field.node)} onChange={(value) => fill(field.node, value)}>
            {field.photos && (photosIn(field.node) > 0 || reader?.state === 'locked') && <PictureReader title={t('reader.needed', { n: String(photosIn(field.node)) })} />}
            {sheet && <FileColumnsPart {...sheet} />}
          </FileField>
        );
      })}
      {others.length > 0 && (
        <Card title={t(files.length ? 'flow.options' : 'flow.fill_in')}>
          <div className="flex flex-col gap-4">{others.map((field) => <FormFieldRow key={field.node} field={field} value={shownValue(field, values)} error={errorOf(field.node)} onChange={(value) => fill(field.node, value)} />)}</div>
        </Card>
      )}
      {fields.length === 0 && repairs.length === 0 && <Note tone="muted" icon={Info}>{t('flow.no_form')}</Note>}
      {ownPhotos && <Note tone="muted" icon={UserRound} title={t('picture.rights_title')}>{t('picture.rights_text')} {wanted.some((need) => need !== 'image_gen') && t('picture.rights_3')}</Note>}
      <CoolCard />
      {children}
    </UseColumn>
  );
}

/** The same switch as in the settings: it is wanted right before a long run. */
function CoolCard() {
  const { state, save } = useSettings();
  if (state.status !== 'ready') return null;
  return (
    <Card>
      <SettingRow title={t('general.cool')} hint={t('general.cool_hint')}>
        <Switch label={t('general.cool')} checked={state.data['power.cool_runs'] === true} onChange={(on) => void save('power.cool_runs', on)} />
      </SettingRow>
    </Card>
  );
}
