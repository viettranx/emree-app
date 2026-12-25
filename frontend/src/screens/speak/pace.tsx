import { Segmented } from '../../components/segmented';
import { t } from '../../lib/translate';
import { Field } from '../pictures/words-page';

const SPEEDS = [{ value: '0.85', label: t('speak.slow') }, { value: '1', label: t('speak.normal') }, { value: '1.2', label: t('speak.fast') }] as const;
const GAPS = [{ value: '300', label: t('speak.short') }, { value: '700', label: t('speak.normal') }, { value: '1300', label: t('speak.long') }] as const;

export function PaceFields({ speed, gap, onChange }: { speed: number; gap: number; onChange: (speed: number, gap: number) => void }) {
  return (
    <div className="grid grid-cols-2 gap-4">
      <Field label={t('speak.speed')}><Segmented label={t('speak.speed')} options={SPEEDS} value={String(speed) as '1'} onChange={(value) => onChange(Number(value), gap)} /></Field>
      <Field label={t('speak.gap')}><Segmented label={t('speak.gap')} options={GAPS} value={String(gap) as '700'} onChange={(value) => onChange(speed, Number(value))} /></Field>
    </div>
  );
}
