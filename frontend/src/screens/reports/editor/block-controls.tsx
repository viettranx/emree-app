import { Check } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { MenuList } from '../../../components/menu';
import { PickButton } from '../../../components/pick-button';
import { cn, FOCUS } from '../../../lib/class-names';
import { t, type TextKey } from '../../../lib/translate';
import type { Block, Change, Draft, Named } from '../report-api';
import { FormDrawing, WidthDrawing } from './form-drawing';

const FORMS: Record<string, TextKey> = { auto: 'report.form_auto', column: 'report.form_column', stack: 'report.form_stack', line: 'report.form_line', bar: 'report.form_bar', share: 'report.form_share', donut: 'report.form_donut', tree: 'report.form_tree', calendar: 'report.form_calendar', mirror: 'report.form_mirror', progress: 'report.form_progress', table: 'report.form_table' };
const GRAINS: Record<string, TextKey> = { auto: 'report.grain_auto', day: 'report.grain_day', week: 'report.grain_week', month: 'report.grain_month', quarter: 'report.grain_quarter', year: 'report.grain_year' };
const tell = (names: Record<string, TextKey>, id: string) => (names[id] ? t(names[id]) : id);

type Props = { block: Block; draft: Draft; locked: boolean; onChange: (change: Change) => void };

/** What can be changed in the chosen part. Only what Go says is possible is offered. */
export function BlockControls({ block, draft: { metrics, roles, grains, tops }, locked, onChange }: Props) {
  const { id, kind, title, form, forms, metric, by, grain, top, half } = block;
  const set = (op: string, value: string) => onChange({ op, block: id, value, to: 0 });
  return (
    <div className="flex flex-col gap-4">
      <Group label={t('report.part_name')}><TitleField key={`${id} ${title}`} title={title} locked={locked} onDone={(next) => set('title', next)} /></Group>
      {forms.length > 0 && (
        <Group label={t('report.form')}>
          <div className={cn('grid gap-2', forms.length === 4 ? 'grid-cols-2' : 'grid-cols-3')}>{forms.map((one) => <Drawn key={one} label={tell(FORMS, one)} on={one === form} locked={locked} onSelect={() => set('form', one)}><FormDrawing form={one} /></Drawn>)}</div>
          {forms.length === 1 && <p className="text-[12.5px] text-text-muted">{t('report.form_only')}</p>}
        </Group>
      )}
      {(metric || by) && (
        <div className="grid grid-cols-2 gap-3">
          {metric && <Group label={t('report.metric')}><NamedPick label={t('report.metric')} list={metrics} value={metric} locked={locked} onChange={(next) => set('metric', next)} /></Group>}
          {by && <Group label={t('report.by')}><NamedPick label={t('report.by')} list={roles} value={by} locked={locked} onChange={(next) => set('by', next)} /></Group>}
        </div>
      )}
      {grain && <Group label={t('report.grain')}><NamedPick label={t('report.grain')} list={grains.map((one) => ({ id: one, name: tell(GRAINS, one) }))} value={grain} locked={locked} onChange={(next) => set('grain', next)} /></Group>}
      {top > 0 && <Group label={t('report.top')}><Row options={tops.map((one) => ({ value: String(one), label: String(one) }))} value={String(top)} locked={locked} onChange={(next) => set('top', next)} /></Group>}
      {(kind === 'chart' || kind === 'share') && (
        <Group label={t('report.width')}>
          <div className="grid grid-cols-2 gap-2">
            <Drawn label={t('report.width_half')} on={half} locked={locked} onSelect={() => set('half', 'true')}><WidthDrawing half /></Drawn>
            <Drawn label={t('report.width_whole')} on={!half} locked={locked} onSelect={() => set('half', 'false')}><WidthDrawing half={false} /></Drawn>
          </div>
        </Group>
      )}
      {kind === 'text' && <p className="text-[13px] leading-[1.6] text-text-secondary">{t('report.remark_text')}</p>}
    </div>
  );
}

const Group = ({ label, children }: { label: string; children: ReactNode }) => (
  <div role="group" aria-label={label} className="flex min-w-0 flex-col gap-1.5"><div className="text-[13px] font-semibold text-text-secondary" aria-hidden>{label}</div>{children}</div>
);

/** Sends the name when the person is done with it, not at every letter. */
function TitleField({ title, locked, onDone }: { title: string; locked: boolean; onDone: (title: string) => void }) {
  const [typed, setTyped] = useState(title);
  const done = () => (typed.trim() ? typed.trim() !== title && onDone(typed.trim()) : setTyped(title));
  return <input value={typed} disabled={locked} aria-label={t('report.part_name')} onChange={(event) => setTyped(event.target.value)} onBlur={done} onKeyDown={(event) => event.key === 'Enter' && !event.nativeEvent.isComposing && done()} className={cn('h-9 w-full rounded-[var(--radius-control)] border border-border bg-surface-primary px-3 text-[13px] disabled:opacity-45', FOCUS)} />;
}

const NamedPick = ({ label, list, value, locked, onChange }: { label: string; list: Named[]; value: string; locked: boolean; onChange: (id: string) => void }) => (
  <PickButton quiet wide label={label} value={list.find(({ id }) => id === value)?.name ?? value} disabled={locked}>
    {(trigger, close) => <MenuList label={label} trigger={trigger} onClose={close} items={list.map(({ id, name }) => ({ label: name, icon: Check, checked: id === value, onSelect: () => id !== value && onChange(id) }))} />}
  </PickButton>
);

const Row = ({ options, value, locked, onChange }: { options: { value: string; label: string }[]; value: string; locked: boolean; onChange: (value: string) => void }) => (
  <div className="flex gap-1 rounded-xl border border-border bg-surface-primary/60 p-1">
    {options.map((one) => <button key={one.value} type="button" aria-pressed={one.value === value} disabled={locked} onClick={() => one.value !== value && onChange(one.value)} className={cn('h-8 min-w-0 flex-1 cursor-pointer rounded-lg px-1.5 text-[13px] font-medium text-text-secondary transition-colors hover:text-text-primary disabled:opacity-45 aria-pressed:bg-accent-fill aria-pressed:text-on-accent', FOCUS)}>{one.label}</button>)}
  </div>
);

const Drawn = ({ label, on, locked, onSelect, children }: { label: string; on: boolean; locked: boolean; onSelect: () => void; children: ReactNode }) => (
  <button type="button" aria-pressed={on} disabled={locked} onClick={() => !on && onSelect()} className={cn('flex min-w-0 cursor-pointer flex-col items-center gap-1 rounded-xl border border-border bg-surface-primary px-1 pb-1.5 pt-2 text-[12.5px] text-text-secondary transition-colors hover:border-text-muted disabled:opacity-45 aria-pressed:border-accent aria-pressed:bg-accent/10 aria-pressed:font-semibold aria-pressed:text-accent-text', FOCUS)}>{children}<span>{label}</span></button>
);
