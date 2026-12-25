import { Check, ChevronDown } from 'lucide-react';
import { useRef, useState } from 'react';
import { IconButton } from '../../components/icon-button';
import { MenuList } from '../../components/menu';
import { TextField } from '../../components/text-field';
import { t } from '../../lib/translate';

type Props = { label: string; value: string; onChange: (value: string) => void; most: number; suggestions: string[] };

/** A word of address: typed freely, or taken from the usual ones. Empty leaves it to the way the person speaks. */
export function SuggestField({ label, value, onChange, most, suggestions }: Props) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  const items = ['', ...suggestions].map((word) => ({ label: word || t('bots.calls_free'), icon: Check, checked: word === value, onSelect: () => onChange(word) }));
  return (
    <TextField label={label} value={value} onChange={onChange} most={most} placeholder={t('bots.calls_free')}>
      <IconButton ref={trigger} size="sm" icon={ChevronDown} label={t('bots.calls_suggest', { label })} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)} />
      {open && <MenuList label={label} trigger={trigger} onClose={close} items={items} />}
    </TextField>
  );
}
