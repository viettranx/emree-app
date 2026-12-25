import type { Setting } from '../../../api/localai/internal/flow';
import { Checkbox } from '../../../components/checkbox';
import { t, type TextKey } from '../../../lib/translate';
import { isRecord } from '../graph';
import { ListEditor } from './list-editor';
import { MiniMixed, MiniSelect, MiniText } from './small-inputs';

/** The editors for settings that are lists or small sums: the types of internal/flow/settings.go. */
export type EditorProps = { setting: Setting; value: unknown; onChange: (value: unknown) => void };

const words = (value: unknown) => (typeof value === 'string' ? value : '');
const rows = (value: unknown) => (Array.isArray(value) ? value : []);
const records = (value: unknown) => rows(value).filter(isRecord);
const choices = <T extends string>(names: Record<T, TextKey>) => (Object.keys(names) as T[]).map((value) => ({ value, label: t(names[value]) }));
const STACK = 'flex flex-col gap-1.5 rounded-xl border border-border p-2';

/** Lines of text, or names of columns. */
export function RowsEditor({ setting, value, onChange }: EditorProps) {
  const column = setting.control === 'columns';
  return (
    <ListEditor label={setting.title_vi} items={rows(value).map(words)} most={setting.max ?? undefined} add={t(column ? 'flow.add_column' : 'flow.add_row')} make={() => ''} onChange={onChange}>
      {(item, set, i) => <MiniText label={t(column ? 'flow.column_n' : 'flow.row_n', { n: String(i + 1) })} placeholder={t(column ? 'flow.column_name' : 'flow.row_text')} value={item} onChange={set} />}
    </ListEditor>
  );
}

export function PairsEditor({ setting, value, onChange }: EditorProps) {
  return (
    <ListEditor label={setting.title_vi} items={records(value)} most={setting.max ?? undefined} add={t('flow.add_pair')} make={() => ({ from: '', to: '' })} onChange={onChange}>
      {(item, set) => (
        <div className="grid grid-cols-2 gap-1.5">
          <MiniText label={t('flow.pair_from')} value={words(item.from)} onChange={(from) => set({ ...item, from })} />
          <MiniText label={t('flow.pair_to')} value={words(item.to)} onChange={(to) => set({ ...item, to })} />
        </div>
      )}
    </ListEditor>
  );
}

export function SortsEditor({ setting, value, onChange }: EditorProps) {
  return (
    <ListEditor label={setting.title_vi} items={records(value)} add={t('flow.add_column')} make={() => ({ column: '' })} onChange={onChange}>
      {(item, set) => (
        <div className="grid grid-cols-2 gap-1.5">
          <MiniText label={t('flow.column_name')} value={words(item.column)} onChange={(column) => set({ ...item, column })} />
          <MiniSelect label={t('flow.order')} value={item.desc === true ? 'down' : 'up'} options={choices({ up: 'flow.order_up', down: 'flow.order_down' })} onChange={(way) => set({ column: item.column, ...(way === 'down' && { desc: true }) })} />
        </div>
      )}
    </ListEditor>
  );
}

const SUMS = { sum: 'flow.sum_sum', count: 'flow.sum_count', avg: 'flow.sum_avg', max: 'flow.sum_max', min: 'flow.sum_min' } as const;
const pick = <T extends string>(value: unknown, names: Record<T, unknown>, otherwise: T): T => (Object.keys(names) as T[]).find((one) => one === value) ?? otherwise;

export function SumsEditor({ setting, value, onChange }: EditorProps) {
  return (
    <ListEditor label={setting.title_vi} items={records(value)} most={setting.max ?? undefined} add={t('flow.add_sum')} make={() => ({ op: 'sum', column: '' })} onChange={onChange}>
      {(item, set) => (
        <div className={STACK}>
          <div className="grid grid-cols-2 gap-1.5">
            <MiniSelect label={t('flow.sum')} value={pick(item.op, SUMS, 'sum')} options={choices(SUMS)} onChange={(op) => set({ ...item, op })} />
            <MiniText label={t('flow.column_name')} value={words(item.column)} onChange={(column) => set({ ...item, column })} />
          </div>
          <MiniText label={t('flow.result_name')} value={words(item.name)} onChange={(name) => set({ op: item.op, column: item.column, ...(name && { name }) })} />
        </div>
      )}
    </ListEditor>
  );
}

const CALCS = { add: 'flow.calc_add', sub: 'flow.calc_sub', mul: 'flow.calc_mul', div: 'flow.calc_div', percent: 'flow.calc_percent', join: 'flow.calc_join' } as const;

/** A column or a number on each side. What is typed as a number is one. */
export function CalcEditor({ value, onChange }: EditorProps) {
  const calc = isRecord(value) ? value : {};
  const side = (name: 'left' | 'right') => {
    const term = isRecord(calc[name]) ? calc[name] : {};
    return typeof term.number === 'number' ? term.number : words(term.column);
  };
  const set = (change: Record<string, unknown>) => onChange({ left: calc.left ?? {}, op: calc.op ?? 'add', right: calc.right ?? {}, ...change });
  const term = (typed: string | number) => (typeof typed === 'number' ? { number: typed } : { column: typed });
  return (
    <div className={STACK}>
      <MiniMixed label={t('flow.calc_left')} value={side('left')} onChange={(typed) => set({ left: term(typed) })} />
      <MiniSelect label={t('flow.calc_op')} value={pick(calc.op, CALCS, 'add')} options={choices(CALCS)} onChange={(op) => set({ op })} />
      <MiniMixed label={t('flow.calc_right')} value={side('right')} onChange={(typed) => set({ right: term(typed) })} />
    </div>
  );
}

const TESTS = { eq: 'flow.op_eq', ne: 'flow.op_ne', gt: 'flow.op_gt', lt: 'flow.op_lt', contains: 'flow.op_contains', empty: 'flow.op_empty' } as const;

export function ConditionsEditor({ setting, value, onChange }: EditorProps) {
  return (
    <ListEditor label={setting.title_vi} items={records(value)} add={t('flow.add_condition')} make={() => ({ op: 'eq', value: '' })} onChange={onChange}>
      {(item, set, i) => (
        <div className={STACK}>
          {i > 0 && <MiniSelect label={t('flow.joined')} value={item.or === true ? 'or' : 'and'} options={choices({ and: 'flow.and', or: 'flow.or' })} onChange={(way) => set({ ...item, or: way === 'or' || undefined })} />}
          <MiniText label={t('flow.condition_field')} value={words(item.field)} onChange={(field) => set({ ...item, field: field || undefined })} />
          <MiniSelect label={t('flow.condition_op')} value={pick(item.op, TESTS, 'eq')} options={choices(TESTS)} onChange={(op) => set({ ...item, op, value: op === 'empty' ? undefined : (item.value ?? '') })} />
          {item.op !== 'empty' && <MiniMixed label={t('flow.condition_value')} value={typeof item.value === 'boolean' ? String(item.value) : typeof item.value === 'number' ? item.value : words(item.value)} onChange={(typed) => set({ ...item, value: typed })} />}
        </div>
      )}
    </ListEditor>
  );
}

export function MultiEditor({ setting, value, onChange }: EditorProps) {
  const chosen = rows(value);
  const options = setting.options ?? [];
  return <div role="group" aria-label={setting.title_vi}>{options.map(({ id, title_vi }) => <Checkbox key={id} label={title_vi} checked={chosen.includes(id)} onChange={(on) => onChange(options.map((one) => one.id).filter((one) => (one === id ? on : chosen.includes(one))))} />)}</div>;
}
