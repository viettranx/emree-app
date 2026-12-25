import type { Field } from '../../api/localai/internal/flow';
import { DateField } from '../../components/date-field';
import { NumberField } from '../../components/number-field';
import { Select } from '../../components/select';
import { Switch } from '../../components/switch';
import { TextField } from '../../components/text-field';
import { t } from '../../lib/translate';

/** Something more a question wants to know. */
export function QuestionField({ field: { title, kind, required, options }, value, onChange }: { field: Field; value: unknown; onChange: (value: unknown) => void }) {
  const label = required || kind === 'bool' ? title : t('flow.not_required', { name: title });
  const text = typeof value === 'string' ? value : '';
  switch (kind) {
    case 'number':
      return <NumberField label={label} value={typeof value === 'number' ? value : undefined} onChange={onChange} />;
    case 'bool':
      return <div className="flex items-center gap-4"><span className="min-w-0 flex-1 text-[13.5px]">{title}</span><Switch label={title} checked={value === true} onChange={onChange} /></div>;
    case 'choice':
      return <Select label={label} value={text} options={(options ?? []).map((one) => ({ value: one, label: one }))} onChange={onChange} />;
    case 'date':
      return <DateField label={label} value={text} onChange={onChange} />;
    default:
      return <TextField label={label} value={text} onChange={onChange} />;
  }
}
