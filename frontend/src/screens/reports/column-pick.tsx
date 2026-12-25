import { Check } from 'lucide-react';
import { MenuList } from '../../components/menu';
import { PickButton } from '../../components/pick-button';
import { t } from '../../lib/translate';
import type { ColumnSample } from './report-api';

type Props = { label: string; columns: ColumnSample[]; value: string; disabled?: boolean; wide?: boolean; /** Needed ones cannot be left out. */ needed?: boolean; onChange: (column: string) => void };

/** One column of the file. What stands in it is shown below its name, because names alone say little. */
export function ColumnPick({ label, columns, value, disabled, wide, needed = false, onChange }: Props) {
  return (
    <PickButton quiet wide={wide} disabled={disabled} label={label} value={value || t(needed ? 'report.choose_column' : 'report.not_used')}>
      {(trigger, close) => (
        <MenuList
          label={label}
          trigger={trigger}
          onClose={close}
          items={[
            ...columns.map(({ name, samples }) => ({ label: name, hint: samples.filter(Boolean).join(' · '), icon: Check, checked: name === value, onSelect: () => name !== value && onChange(name) })),
            ...(needed ? [] : [{ label: t('report.not_used'), icon: Check, checked: !value, separated: true, onSelect: () => value && onChange('') }]),
          ]}
        />
      )}
    </PickButton>
  );
}
