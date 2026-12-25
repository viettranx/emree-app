import { useRef, useState } from 'react';
import type { Look } from '../../api/localai/internal/fashion';
import { Button } from '../../components/button';
import { Checkbox } from '../../components/checkbox';
import { Dialog } from '../../components/dialog';
import { TextField } from '../../components/text-field';
import { lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashionStore } from './fashion-context';

/** The names that internal/fashion/recipe.go knows. */
const REASONS = [
  { id: 'color', label: 'fashion.wrong_color' },
  { id: 'details', label: 'fashion.wrong_details' },
  { id: 'body', label: 'fashion.wrong_body' },
  { id: 'face', label: 'fashion.wrong_face' },
  { id: 'pose', label: 'fashion.wrong_pose' },
] as const;
const MOST = 200;

export function RedoDialog({ look, onClose }: { look: Look; onClose: () => void }) {
  const store = useFashionStore();
  const { busy, run } = useAction();
  const first = useRef<HTMLButtonElement>(null);
  const [reasons, setReasons] = useState<string[]>([]);
  const [note, setNote] = useState('');
  const redo = async () => {
    if (await run(() => store.redo(look.id, { reasons, note }))) onClose();
  };
  return (
    <Dialog
      title={t('fashion.redo_title')}
      text={t('fashion.redo_text')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button ref={first} variant="primary" loading={busy} disabled={lettersOver(note, MOST) > 0} onClick={() => void redo()}>{t('fashion.redo_yes')}</Button>
        </>
      }
    >
      <div role="group" aria-label={t('fashion.redo_what')} className="text-text-primary">
        <p className="mb-1 text-[13px] font-medium text-text-secondary">{t('fashion.redo_what')}</p>
        {REASONS.map(({ id, label }) => (
          <Checkbox key={id} label={t(label)} checked={reasons.includes(id)} onChange={(on) => setReasons(on ? [...reasons, id] : reasons.filter((one) => one !== id))} />
        ))}
      </div>
      <TextField label={t('fashion.redo_note')} placeholder={t('fashion.redo_example')} value={note} onChange={setNote} most={MOST} />
    </Dialog>
  );
}
