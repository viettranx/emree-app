import { useState } from 'react';
import { readNumber, tellNumber } from '../lib/read-number';
import { t } from '../lib/translate';
import { TextField } from './text-field';

type Props = { label: string; value: number | undefined; onChange: (value: number | undefined) => void; placeholder?: string; unit?: string; least?: number; most?: number; whole?: boolean; error?: string };

/** One number. What is typed stays as it is typed; only a number goes out. */
export function NumberField({ label, value, onChange, placeholder, unit, least = -Infinity, most = Infinity, whole = false, error }: Props) {
  const [typed, setTyped] = useState('');
  // The number may also change from outside, for instance when a step is undone.
  const stands = readNumber(typed) === value;
  const shown = stands ? typed : value === undefined ? '' : tellNumber(value);
  let wrong = error;
  if (stands && typed.trim() && value === undefined) wrong = t('field.no_number');
  else if (value !== undefined && whole && !Number.isInteger(value)) wrong = t('field.whole');
  else if (value !== undefined && value < least) wrong = t('field.least', { n: tellNumber(least) });
  else if (value !== undefined && value > most) wrong = t('field.most', { n: tellNumber(most) });
  const change = (text: string) => {
    setTyped(text);
    onChange(readNumber(text));
  };
  return <TextField label={unit ? `${label} (${unit})` : label} value={shown} onChange={change} placeholder={placeholder} error={wrong} />;
}
