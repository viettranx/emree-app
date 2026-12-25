import { useId, useRef, useState, type FormEvent } from 'react';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { TextArea } from '../../components/text-area';
import { TextField } from '../../components/text-field';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';

/** The limits of internal/knowledge/knowledge.go. */
const MOST_NAME = 200;
const MOST_ABOUT = 1000;

type Props = { title: string; confirm: string; start?: { name: string; about: string }; onClose: () => void; /** The dialog stays open when this fails. */ onDone: (name: string, about: string) => Promise<void> };

/** Asks for the name of a set and what it is for. */
export function SetDialog({ title, confirm, start = { name: '', about: '' }, onClose, onDone }: Props) {
  const [name, setName] = useState(start.name);
  const [about, setAbout] = useState(start.about);
  const field = useRef<HTMLInputElement>(null);
  const form = useId();
  const { busy, run } = useAction();
  const fits = name.trim() !== '' && !lettersOver(name, MOST_NAME) && !lettersOver(about, MOST_ABOUT);
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (fits && !busy && (await run(() => onDone(name.trim(), about.trim())))) onClose();
  };
  return (
    <Dialog
      title={title}
      first={field}
      onClose={onClose}
      footer={<><Button onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" form={form} variant="primary" disabled={!fits} loading={busy}>{confirm}</Button></>}
    >
      <form id={form} onSubmit={(event) => void send(event)} className="flex flex-col gap-3.5 text-text-primary">
        <TextField label={t('knowledge.name')} field={field} value={name} onChange={setName} most={MOST_NAME} placeholder={t('knowledge.name_example')} />
        <TextArea label={t('knowledge.about')} rows={3} value={about} onChange={setAbout} most={MOST_ABOUT} placeholder={t('knowledge.about_example')} />
      </form>
    </Dialog>
  );
}
