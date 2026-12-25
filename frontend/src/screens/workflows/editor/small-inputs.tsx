import { Check, ChevronDown } from 'lucide-react';
import { useRef, useState } from 'react';
import { MenuList } from '../../../components/menu';
import { cn, FOCUS } from '../../../lib/class-names';
import { readNumber, tellNumber } from '../../../lib/read-number';

const BOX = 'h-9 w-full min-w-0 rounded-[var(--radius-control)] border border-border bg-surface-primary px-2.5 text-[13px]';

/** A line of text inside a row that already says what it is. */
export function MiniText({ label, value, onChange, placeholder }: { label: string; value: string; onChange: (value: string) => void; placeholder?: string }) {
  return <input value={value} aria-label={label} placeholder={placeholder ?? label} title={value} onChange={(event) => onChange(event.target.value)} className={cn(BOX, 'placeholder:text-text-muted', FOCUS)} />;
}

/** A code such as 007 and a very long one stay text, or they would lose something. */
const meaningOf = (text: string): string | number => (/^\s*-?0\d/.test(text) || text.replace(/\D/g, '').length > 15 ? text : (readNumber(text) ?? text));

/** A text or a number, whichever is typed. What is typed stays as it is typed until the value changes elsewhere. */
export function MiniMixed({ label, value, onChange }: { label: string; value: string | number; onChange: (value: string | number) => void }) {
  const [typed, setTyped] = useState('');
  const shown = meaningOf(typed) === value ? typed : typeof value === 'number' ? tellNumber(value) : value;
  return <MiniText label={label} value={shown} onChange={(text) => { setTyped(text); onChange(meaningOf(text)); }} />;
}

export function MiniSelect<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: readonly { value: T; label: string }[]; onChange: (value: T) => void }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const shown = options.find((one) => one.value === value)?.label ?? '';
  return (
    <>
      <button ref={trigger} type="button" aria-label={`${label}: ${shown}`} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} className={cn(BOX, 'flex cursor-pointer items-center gap-1.5 text-left hover:border-text-muted', FOCUS)}>
        <span className="min-w-0 flex-1 truncate" title={shown}>{shown}</span>
        <ChevronDown className="size-3.5 shrink-0 text-text-muted" aria-hidden />
      </button>
      {open && (
        <MenuList
          label={label}
          trigger={trigger}
          onClose={(back) => { setOpen(false); if (back) trigger.current?.focus(); }}
          items={options.map((one) => ({ label: one.label, icon: Check, checked: one.value === value, onSelect: () => onChange(one.value) }))}
        />
      )}
    </>
  );
}

/** A few choices as buttons, which may break into several lines: the panel is narrow. */
export function Choices({ label, value, options, onChange }: { label: string; value: string; options: { id: string; title_vi: string }[]; onChange: (value: string) => void }) {
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-1.5">
      {options.map(({ id, title_vi }) => (
        <button key={id} type="button" role="radio" aria-checked={id === value} onClick={() => onChange(id)} className={cn('min-h-8 cursor-pointer rounded-lg border border-border bg-surface-primary px-2.5 py-1 text-[13px] font-medium text-text-secondary hover:border-text-muted aria-checked:border-accent aria-checked:bg-accent/12 aria-checked:text-accent-text', FOCUS)}>{title_vi}</button>
      ))}
    </div>
  );
}
