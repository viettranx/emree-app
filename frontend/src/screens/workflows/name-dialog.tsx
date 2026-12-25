import { useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { TextField } from '../../components/text-field';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { MAX_NAME } from './graph';

type Props = { title: string; label?: string; start: string; confirm: string; onClose: () => void; /** The dialog stays open when this fails. */ onDone: (name: string) => Promise<void>; children?: ReactNode; /** Stands before the name. */ above?: ReactNode };

/** Asks for a name. */
export function NameDialog({ title, label = t('flow.name'), start, confirm, onClose, onDone, children, above }: Props) {
  const [name, setName] = useState(start);
  const field = useRef<HTMLInputElement>(null);
  const { busy, run } = useAction();
  const fits = name.trim() !== '' && !lettersOver(name, MAX_NAME);
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (fits && !busy && (await run(() => onDone(name.trim())))) onClose();
  };
  return (
    <Dialog
      title={title}
      first={field}
      onClose={onClose}
      footer={<><Button onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" form="name-form" variant="primary" disabled={!fits} loading={busy}>{confirm}</Button></>}
    >
      {above}
      <form id="name-form" onSubmit={(event) => void send(event)} className="flex flex-col gap-3.5 text-text-primary">
        <TextField label={label} field={field} value={name} onChange={setName} most={MAX_NAME} />
        {children}
      </form>
    </Dialog>
  );
}
