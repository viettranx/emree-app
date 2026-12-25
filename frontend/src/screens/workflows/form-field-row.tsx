import { Checkbox } from '../../components/checkbox';
import { NumberField } from '../../components/number-field';
import { Select } from '../../components/select';
import { Switch } from '../../components/switch';
import { TextArea } from '../../components/text-area';
import { TextField } from '../../components/text-field';
import { t } from '../../lib/translate';
import type { FormField } from './form-values';

type Props = { field: FormField; value: unknown; error?: string; onChange: (value: unknown) => void };

/** One question of a workflow, asked the way its node wants it. */
export function FormFieldRow({ field, value, error, onChange }: Props) {
  const { name, hint, required } = field;
  const label = required || field.control === 'switch' || field.control === 'choice' ? name : t('flow.not_required', { name });
  const typed = typeof value === 'string' ? value : '';
  const below = hint && <p className="mt-1 text-caption text-text-muted">{hint}</p>;
  switch (field.control) {
    case 'text':
      if (field.lines) return <TextArea label={label} hint={hint} rows={3} value={typed} most={field.most} placeholder={field.start} error={error} onChange={onChange} />;
      return <div><TextField label={label} value={typed} most={field.most} placeholder={field.start} error={error} onChange={onChange} />{below}</div>;
    case 'number':
      return <div><NumberField label={label} unit={field.unit} value={typeof value === 'number' ? value : undefined} least={field.least} most={field.most} error={error} onChange={onChange} />{below}</div>;
    case 'switch':
      return <div className="flex items-center gap-4"><div className="min-w-0 flex-1 text-[13.5px]">{name}{below}</div><Switch label={name} checked={value === true} onChange={onChange} /></div>;
    case 'choice':
      return <div><Select label={label} options={field.options.map((one) => ({ value: one, label: one }))} value={typed} onChange={onChange} />{below}</div>;
    case 'choices': {
      const chosen = Array.isArray(value) ? value : [];
      return (
        <fieldset>
          <legend className="mb-1 text-[13px] font-medium text-text-secondary">{label}</legend>
          {field.options.map((one) => <Checkbox key={one} label={one} checked={chosen.includes(one)} onChange={(on) => onChange(field.options.filter((other) => (other === one ? on : chosen.includes(other))))} />)}
        </fieldset>
      );
    }
    case 'files':
      return null; // has a card of its own
  }
}
