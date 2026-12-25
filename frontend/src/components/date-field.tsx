import { useState } from 'react';
import { formatDay } from '../lib/format';
import { t } from '../lib/translate';
import { TextField } from './text-field';

const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];

/** Reads "5/1/2027" and "5 Jan 2027" as "2027-01-05". Empty when there is no such day. */
export function readDay(text: string): string {
  const [, day = '', typed = '', year = ''] = /^\s*(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})\s*$/.exec(text) ?? /^\s*(\d{1,2})\s+([a-z]{3,9})\s+(\d{4})\s*$/i.exec(text) ?? [];
  const month = /^\d/.test(typed) ? typed : String(MONTHS.indexOf(typed.slice(0, 3).toLowerCase()) + 1);
  const iso = `${year}-${month.padStart(2, '0')}-${day.padStart(2, '0')}`;
  const at = new Date(`${iso}T00:00:00Z`);
  return !Number.isNaN(at.getTime()) && at.toISOString().startsWith(iso) ? iso : '';
}

/** A day, typed the way it is written here. What goes out is "2027-01-05", or nothing. */
export function DateField({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) {
  const [typed, setTyped] = useState(value && formatDay(value));
  const change = (text: string) => {
    setTyped(text);
    onChange(readDay(text));
  };
  return <TextField label={label} value={typed} placeholder={t('field.day_hint')} error={typed.trim() && !readDay(typed) ? t('field.no_day') : undefined} onChange={change} />;
}
