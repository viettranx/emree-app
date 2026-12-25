import { Plug, Unplug } from 'lucide-react';
import type { Manifest, Setting } from '../../../api/localai/internal/flow';
import { IconButton } from '../../../components/icon-button';
import { NumberField } from '../../../components/number-field';
import { Select } from '../../../components/select';
import { Slider } from '../../../components/slider';
import { Switch } from '../../../components/switch';
import { TextArea } from '../../../components/text-area';
import { lettersOver, formatCount } from '../../../lib/count-letters';
import { tellNumber } from '../../../lib/read-number';
import { t } from '../../../lib/translate';
import type { GraphNode } from '../graph';
import { inputsOf, takesWire } from '../ports';
import { valueOf, withValue } from '../setting-values';
import { setParams } from './edit-graph';
import { useEditor, useEditorStore } from './editor-context';
import { FieldsEditor } from './fields-editor';
import { ModelField } from './model-field';
import { PromptField } from './prompt-field';
import { insertsFor } from './prompt-inserts';
import { CalcEditor, ConditionsEditor, MultiEditor, PairsEditor, RowsEditor, SortsEditor, SumsEditor, type EditorProps } from './row-editors';
import { Choices, MiniMixed, MiniText } from './small-inputs';

const LISTS: Record<string, (props: EditorProps) => React.ReactNode> = {
  rows: RowsEditor, columns: RowsEditor, pairs: PairsEditor, sorts: SortsEditor, sums: SumsEditor, calc: CalcEditor, conditions: ConditionsEditor, multi: MultiEditor, fields: FieldsEditor, shape: FieldsEditor,
};
/** Controls that carry their own name; the others stand below it. */
const NAMED = new Set(['number', 'slider']);

/** One setting of a node with the control Go asks for, or the wire that brings its value. */
export function SettingField({ node, manifest, setting }: { node: GraphNode; manifest: Manifest; setting: Setting }) {
  const store = useEditorStore();
  const problem = useEditor((state) => state.problems.find((one) => one.node === node.id && one.port === setting.id && !one.warning));
  const card = useEditor((state) => state.drawing.cards[node.id]);
  const wire = useEditor((state) => state.drawing.wires.find((one) => one.target === node.id && one.targetHandle === setting.id));
  const from = useEditor((state) => (wire ? state.drawing.cards[wire.source]?.title : undefined));
  const { id, title_vi: title, hint_vi: hint, control } = setting;
  const step = `${node.id}.${id}`;
  const value = valueOf(setting, node.params);
  const set = (next: unknown) =>
    store.edit((graph) => {
      const now = graph.nodes.find((one) => one.id === node.id);
      return now ? setParams(graph, node.id, withValue(setting, now.params, next), store.manifests, (one, kind, wired) => inputsOf(one, kind, wired)) : graph;
    }, step);
  const plugged = !!card?.inputs.some((port) => port.source === 'setting' && port.id === id);
  const wrong = problem && <p role="alert" className="mt-1 text-caption text-error">{problem.message_vi}</p>;
  const plug = takesWire(setting, manifest, node) && <IconButton size="sm" icon={plugged ? Unplug : Plug} label={t(plugged ? 'flow.unplug' : 'flow.plug', { name: title })} onClick={() => store.plug(node.id, id, !plugged)} />;

  if (control === 'toggle' && !plugged) {
    return (
      <div>
        <div className="flex items-center gap-2">
          <span className="min-w-0 flex-1 text-[13px] font-medium text-text-secondary">{title}</span>
          {plug}
          <Switch label={title} checked={value === true} onChange={set} />
        </div>
        {hint && <p className="mt-1 text-caption text-text-muted">{hint}</p>}
        {wrong}
      </div>
    );
  }
  const head = !NAMED.has(control) || plugged;
  return (
    <div className="min-w-0">
      {(head || plug) && (
        <div className={head ? 'mb-1.5 flex min-h-6 items-center gap-2' : 'float-right -mt-1.5'}>
          {head && <span className="min-w-0 flex-1 text-[13px] font-medium text-text-secondary">{title}</span>}
          {plug && <span className="-my-1">{plug}</span>}
        </div>
      )}
      {plugged ? <p className="rounded-[var(--radius-control)] border border-dashed border-border px-3 py-2 text-[13px] text-text-secondary">{from ? t('flow.from_node', { name: from }) : t('flow.plugged', { name: title })}</p> : <Control node={node} manifest={manifest} setting={setting} value={value} error={!!problem} step={step} onChange={set} />}
      {hint && <p className="mt-1 text-caption text-text-muted">{hint}</p>}
      {wrong}
    </div>
  );
}

type ControlProps = EditorProps & { node: GraphNode; manifest: Manifest; error: boolean; step: string };

function Control({ node, manifest, setting, value, error, step, onChange }: ControlProps) {
  const store = useEditorStore();
  const { id, title_vi: title, control, options = [], min, max, whole, unit_vi: unit, required } = setting;
  const own = node.params?.[id];
  const text = typeof value === 'string' ? value : '';
  const List = LISTS[control];
  if (List) return <List setting={setting} value={value} onChange={onChange} />;
  switch (control) {
    case 'number':
      return <NumberField label={title} unit={unit} value={typeof own === 'number' ? own : undefined} placeholder={typeof setting.default === 'number' ? tellNumber(setting.default) : required ? undefined : t('flow.may_be_empty')} least={min ?? undefined} most={max ?? undefined} whole={whole} onChange={onChange} />;
    case 'slider': {
      const least = min ?? 0;
      const most = max ?? 100;
      return <Slider label={title} unit={unit} value={typeof value === 'number' ? value : least} least={least} most={most} step={whole || most - least > 20 ? 1 : 0.1} onChange={onChange} />;
    }
    case 'segmented':
      return <Choices label={title} value={text} options={options} onChange={onChange} />;
    case 'select':
      return <div className="[&>div>span]:hidden"><Select label={title} value={text} options={options.map((one) => ({ value: one.id, label: one.title_vi }))} onChange={onChange} /></div>;
    case 'model':
      return <ModelField label={title} role={manifest.can.role ?? ''} value={text} onChange={onChange} />;
    case 'prompt':
      return <PromptField label={title} value={value} error={error} readOnly={store.state.readOnly} inserts={insertsFor(store, node, step)} onChange={(pieces) => onChange(pieces.length ? pieces : undefined)} />;
    case 'scalar':
      return <Scalar kind={node.params?.kind} label={title} value={value} onChange={onChange} />;
    case 'textarea':
      return <TextArea label={title} unseen rows={4} most={max ?? undefined} value={text} onChange={onChange} />;
    default: {
      const over = lettersOver(text, max ?? Infinity);
      return <><MiniText label={title} placeholder={required ? undefined : t('flow.may_be_empty')} value={text} onChange={onChange} />{over > 0 && <p role="alert" className="mt-1 text-caption text-error">{t('field.too_long', { n: formatCount(over) })}</p>}</>;
    }
  }
}

/** A text, a number, or yes and no, as the setting above says. */
function Scalar({ kind, label, value, onChange }: { kind: unknown; label: string; value: unknown; onChange: (value: unknown) => void }) {
  if (kind === 'bool') return <Switch label={label} checked={value === true} onChange={onChange} />;
  if (kind === 'number') return <MiniMixed label={label} value={typeof value === 'number' || typeof value === 'string' ? value : ''} onChange={onChange} />;
  return <MiniText label={label} value={typeof value === 'string' ? value : ''} onChange={onChange} />;
}
