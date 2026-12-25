import { Asterisk } from 'lucide-react';
import { IconButton } from '../../../components/icon-button';
import { t, type TextKey } from '../../../lib/translate';
import { isRecord } from '../graph';
import { ListEditor } from './list-editor';
import type { EditorProps } from './row-editors';
import { MiniSelect, MiniText } from './small-inputs';

const KINDS = { text: 'flow.field_text', number: 'flow.field_number', money: 'flow.field_money', bool: 'flow.field_bool', date: 'flow.field_date', choice: 'flow.field_choice', group: 'flow.field_group' } as const satisfies Record<string, TextKey>;
type FieldKind = keyof typeof KINDS;
type Row = Record<string, unknown>;

const words = (value: unknown) => (typeof value === 'string' ? value : '');
const kindOf = (value: unknown): FieldKind => (Object.keys(KINDS) as FieldKind[]).find((kind) => kind === value) ?? 'text';

function freeFieldId(rows: Row[]): string {
  let n = rows.length + 1;
  while (rows.some(({ id }) => id === `f${n}`)) n++;
  return `f${n}`;
}

/** The parts of a record: what a model takes out of a text, or what a question asks for. Only the first kind has money and groups. */
export function FieldsEditor({ setting, value, onChange }: EditorProps) {
  return <Fields label={setting.title_vi} shape={setting.control === 'shape'} groups={setting.control === 'shape'} rows={Array.isArray(value) ? value.filter(isRecord) : []} most={setting.max ?? 40} onChange={onChange} />;
}

type Props = { label: string; shape: boolean; groups: boolean; rows: Row[]; most?: number; onChange: (rows: Row[]) => void };

function Fields({ label, shape, groups, rows, most, onChange }: Props) {
  const kinds = (Object.keys(KINDS) as FieldKind[]).filter((kind) => (kind !== 'money' || shape) && (kind !== 'group' || groups));
  return (
    <ListEditor label={label} items={rows} most={most} add={t('flow.add_field')} make={() => ({ id: freeFieldId(rows), title: '', kind: 'text' })} onChange={onChange}>
      {(row, set) => {
        const kind = kindOf(row.kind);
        const turn = (next: FieldKind) => {
          const { options: _, fields: __, ...rest } = row;
          set({ ...rest, kind: next, ...(next === 'choice' && { options: [''] }), ...(next === 'group' && { fields: [{ id: 'f1', title: '', kind: 'text' }] }) });
        };
        return (
          <div className="flex flex-col gap-1.5">
            <div className="flex items-center gap-1.5">
              <div className="min-w-0 flex-[3]"><MiniText label={t('flow.field_name')} value={words(row.title)} onChange={(title) => set({ ...row, title })} /></div>
              <div className="min-w-0 flex-[2]"><MiniSelect label={t('flow.field_kind')} value={kind} options={kinds.map((one) => ({ value: one, label: t(KINDS[one]) }))} onChange={turn} /></div>
              <IconButton size="sm" icon={Asterisk} label={t('flow.field_required')} aria-pressed={row.required === true} className="aria-pressed:text-accent" onClick={() => set({ ...row, required: row.required !== true || undefined })} />
            </div>
            {shape && <MiniText label={t('flow.field_about')} value={words(row.about)} onChange={(about) => set({ ...row, about: about || undefined })} />}
            {kind === 'choice' && (
              <div className="border-l-2 border-border pl-2.5">
                <ListEditor label={t('flow.field_options')} items={Array.isArray(row.options) ? row.options.map(words) : []} add={t('flow.add_option')} make={() => ''} onChange={(options) => set({ ...row, options })}>
                  {(option, change, i) => <MiniText label={t('flow.option_n', { n: String(i + 1) })} value={option} onChange={change} />}
                </ListEditor>
              </div>
            )}
            {kind === 'group' && (
              <div className="border-l-2 border-border pl-2.5">
                <Fields label={words(row.title) || t('flow.field_group')} shape={shape} groups={false} rows={Array.isArray(row.fields) ? row.fields.filter(isRecord) : []} onChange={(fields) => set({ ...row, fields })} />
              </div>
            )}
          </div>
        );
      }}
    </ListEditor>
  );
}
