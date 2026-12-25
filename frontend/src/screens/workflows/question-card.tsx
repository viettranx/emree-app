import { Check, CircleStop, Hand } from 'lucide-react';
import { useState } from 'react';
import type { Field, Question, Value } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { Checkbox } from '../../components/checkbox';
import { useConfirm } from '../../components/confirm-dialog';
import { StateIcon } from '../../components/state-icon';
import { formatMoment } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { canEdit, EditValue } from './edit-value';
import { QuestionField } from './question-field';
import { useWorkflowsStore } from './workflows-context';
import { PickPictures } from './pick-pictures';
import { arePictures } from './value-parts';
import { ValueView } from './value-view';

/** A run waits here until the person has looked at something. */
export function QuestionCard({ question, title }: { question: Question; title: string }) {
  const store = useWorkflowsStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const [edited, setEdited] = useState<Value | null>(null);
  const [filled, setFilled] = useState<Record<string, unknown>>({});
  const [ticked, setTicked] = useState<number[]>([]);
  const { value, late, due_at, item } = question;
  const all = arePictures(value) ? (value.items ?? []).flatMap((one, i) => (one.gap ? [] : [i])) : [];
  const [left, setLeft] = useState<number[]>([]); // pictures that do not go on
  const kept = all.filter((i) => !left.includes(i));
  const list = question.check ?? [];
  const fields: Field[] = question.fields ?? [];
  const editable = question.editable && canEdit(value);
  const missing = fields.some(({ id, kind, required }) => required && kind !== 'bool' && (filled[id] === undefined || filled[id] === ''));
  const ready = ticked.length === list.length && !missing && (all.length === 0 || kept.length > 0);
  const yes = () => {
    // A switch that nobody touched means no.
    const answers = Object.fromEntries(fields.map(({ id, kind }) => [id, filled[id] ?? (kind === 'bool' ? false : undefined)]).filter(([, one]) => one !== undefined && one !== ''));
    void run(() => store.answer(question, { ok: true, ...(edited && { value: edited }), ...(left.length > 0 && { keep: kept }), ...(fields.length && { fields: answers }) }));
  };
  const no = async () => {
    if (await confirm({ title: t('flow.reject_title'), text: t('flow.reject_text'), confirmLabel: t('flow.reject'), danger: true })) void run(() => store.answer(question, { ok: false }));
  };
  return (
    <section aria-label={title} className="flex flex-col gap-3.5 rounded-[var(--radius-panel)] border border-warning/50 bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary">
      <div className="flex items-start gap-3">
        <StateIcon icon={Hand} tone="slow" label={t('flow.node_asking')} />
        <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <h3 className="text-[14.5px] font-semibold">{question.question}</h3>
          <p className="text-caption text-text-muted">{item > 0 ? t('flow.error_item', { name: title, n: String(item + 1) }) : title}</p>
        </div>
      </div>
      {all.length > 0 ? <PickPictures items={value.items ?? []} left={left} onChange={setLeft} /> : editable ? <EditValue value={edited ?? value} onChange={setEdited} /> : <div className="max-h-[480px] overflow-y-auto rounded-xl border border-border p-3.5"><ValueView value={value} /></div>}
      {fields.length > 0 && <div className="flex flex-col gap-3.5">{fields.map((field) => <QuestionField key={field.id} field={field} value={filled[field.id]} onChange={(next) => setFilled({ ...filled, [field.id]: next })} />)}</div>}
      {list.length > 0 && <div>{list.map((one, i) => <Checkbox key={i} label={one} checked={ticked.includes(i)} onChange={(on) => setTicked(on ? [...ticked, i] : ticked.filter((other) => other !== i))} />)}</div>}
      <div className="flex flex-wrap items-center gap-2">
        <span className="min-w-0 flex-1 text-caption text-text-secondary">{due_at && t(late === 'use' ? 'flow.late_use' : 'flow.late_stop', { at: formatMoment(due_at) })}</span>
        <Button icon={CircleStop} disabled={busy} onClick={() => void no()}>{t('flow.reject')}</Button>
        <Button variant="primary" icon={Check} loading={busy} disabled={!ready} onClick={yes}>{all.length > 0 ? t('flow.approve_some', { n: String(kept.length) }) : t('flow.approve')}</Button>
      </div>
    </section>
  );
}
