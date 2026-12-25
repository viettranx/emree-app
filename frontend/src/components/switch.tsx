import { FOCUS } from '../lib/class-names';

type Props = { label: string; checked: boolean; onChange: (checked: boolean) => void };

export function Switch({ label, checked, onChange }: Props) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`group relative h-[22px] w-10 shrink-0 cursor-pointer rounded-full border border-border bg-surface-tertiary transition-colors duration-150 aria-checked:border-accent aria-checked:bg-accent ${FOCUS}`}
    >
      <span className="absolute left-0.5 top-0.5 size-4 rounded-full bg-text-muted shadow transition-transform duration-150 group-aria-checked:translate-x-[18px] group-aria-checked:bg-on-accent" />
    </button>
  );
}
