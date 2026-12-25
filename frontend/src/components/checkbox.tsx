import { Check } from 'lucide-react';
import { FOCUS } from '../lib/class-names';

import type { ReactNode } from 'react';

type Props = { label: ReactNode; checked: boolean; onChange: (checked: boolean) => void; disabled?: boolean };

/** A drawn checkbox. It is a real button, so Space, Enter and Tab work by themselves. */
export function Checkbox({ label, checked, onChange, disabled }: Props) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`group flex w-full items-start gap-2.5 rounded-lg py-1.5 text-left disabled:opacity-60 ${FOCUS}`}
    >
      <span className="mt-px grid size-[18px] shrink-0 place-items-center rounded-md border-[1.5px] border-text-muted bg-surface-primary text-transparent transition-colors duration-150 group-aria-checked:border-accent-fill group-aria-checked:bg-accent-fill group-aria-checked:text-on-accent">
        <Check className="size-3 shrink-0" aria-hidden />
      </span>
      <span className="min-w-0 flex-1 text-body">{label}</span>
    </button>
  );
}
