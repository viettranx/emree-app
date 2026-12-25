import { FOCUS } from '../lib/class-names';
import { tellNumber } from '../lib/read-number';

type Props = { label: string; value: number; onChange: (value: number) => void; least: number; most: number; step: number; unit?: string };

/** A number between two others, with its value beside its name. */
export function Slider({ label, value, onChange, least, most, step, unit = '' }: Props) {
  const shown = `${tellNumber(value)}${unit === '%' || unit === '°' ? unit : unit && ` ${unit}`}`;
  return (
    <label className="block min-w-0">
      <span className="mb-1.5 flex items-baseline justify-between gap-3 text-[13px] font-medium text-text-secondary">
        {label}
        <b className="font-semibold tabular-nums text-text-primary">{shown}</b>
      </span>
      <input
        type="range"
        min={least}
        max={most}
        step={step}
        value={value}
        aria-valuetext={shown}
        onChange={(event) => onChange(Number(event.target.value))}
        className={`slider block h-5 w-full cursor-pointer rounded ${FOCUS}`}
        style={{ '--filled': `${((value - least) / (most - least)) * 100}%` } as React.CSSProperties}
      />
    </label>
  );
}
