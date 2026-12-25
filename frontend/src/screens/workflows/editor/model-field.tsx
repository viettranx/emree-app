import { Check, ChevronDown, Sparkles } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { MenuList } from '../../../components/menu';
import { cn, FOCUS } from '../../../lib/class-names';
import { t } from '../../../lib/translate';
import { ModelLogo } from '../../models/model-logo';
import { useModels, useModelsStore } from '../../models/models-context';

/** The model of a node: the one this machine uses for that work, or another one that is here. */
export function ModelField({ label, role, value, onChange }: { label: string; role: string; value: string; onChange: (value: string) => void }) {
  const store = useModelsStore();
  const view = useModels((state) => state.view);
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  useEffect(() => void store.load(), [store]);
  const models = view.status === 'ready' ? view.data.models.filter((one) => one.installed && one.roles.includes(role)) : [];
  const usual = models.find((one) => one.used_for.includes(role));
  const own = value ? models.find((one) => one.id === value) : undefined;
  const shown = own ?? (value ? undefined : usual);
  const name = own ? own.name : value ? t('flow.model_gone') : usual ? t('flow.model_usual', { name: usual.name }) : t('flow.model_none');
  return (
    <div>
      <button ref={trigger} type="button" aria-label={`${label}: ${name}`} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} className={cn('flex min-h-10 w-full cursor-pointer items-center gap-2.5 rounded-[var(--radius-control)] border border-border bg-surface-primary px-3 py-1.5 text-left text-body hover:border-text-muted', FOCUS)}>
        {shown ? <ModelLogo family={shown.family} size="xs" /> : <Sparkles className="size-4 shrink-0 text-text-muted" aria-hidden />}
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{name}</span>
        <ChevronDown className="size-3.5 shrink-0 text-text-muted" aria-hidden />
      </button>
      {open && (
        <MenuList
          label={label}
          trigger={trigger}
          onClose={(back) => { setOpen(false); if (back) trigger.current?.focus(); }}
          items={[{ label: t('flow.model_auto'), icon: Check, checked: !value, onSelect: () => onChange('') }, ...models.map((one) => ({ label: one.name, icon: Check, checked: one.id === value, onSelect: () => onChange(one.id) }))]}
        />
      )}
    </div>
  );
}
