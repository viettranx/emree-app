import { Trash2 } from 'lucide-react';
import { useRef, useState } from 'react';
import { Button } from '../../../components/button';
import { Dialog } from '../../../components/dialog';
import { Select } from '../../../components/select';
import { TextField } from '../../../components/text-field';
import { t } from '../../../lib/translate';
import type { Segment } from '../setting-values';
import { nameOfPiece } from './prompt-dom';

const FORMATS = ['', 'upper', 'date', 'number'] as const;

/** How one place in a text is shown, and what stands there when nothing came. Null takes it out. */
export function PieceDialog({ piece, onClose, onDone }: { piece: Segment; onClose: () => void; onDone: (piece: Segment | null) => void }) {
  const [draft, setDraft] = useState(piece);
  const first = useRef<HTMLButtonElement>(null);
  const set = (key: keyof Segment, value: string) => setDraft(({ [key]: _, ...rest }) => (value ? { ...rest, [key]: value } : rest));
  const filled = !!(draft.auto || draft.field?.trim() || draft.var);
  return (
    <Dialog
      title={nameOfPiece(piece)}
      text={t('flow.piece_text')}
      first={first}
      onClose={onClose}
      footer={<><Button variant="danger" icon={Trash2} onClick={() => onDone(null)}>{t('flow.piece_remove')}</Button><Button ref={first} variant="primary" disabled={!filled} onClick={() => onDone(draft)}>{t('flow.piece_ok')}</Button></>}
    >
      <div className="flex flex-col gap-3.5 text-text-primary">
        {draft.var !== undefined && <TextField label={t('flow.piece_name')} value={draft.label ?? ''} most={200} onChange={(value) => set('label', value)} />}
        {draft.auto === undefined && draft.var === undefined && <TextField label={t('flow.piece_field')} value={draft.field ?? ''} most={200} onChange={(value) => setDraft({ ...draft, field: value })} />}
        <Select label={t('flow.piece_format')} value={FORMATS.find((one) => one === draft.format) ?? ''} options={FORMATS.map((one) => ({ value: one, label: t(`flow.format_${one || 'plain'}`) }))} onChange={(value) => set('format', value)} />
        {!draft.auto && <TextField label={t('flow.piece_empty')} value={draft.empty ?? ''} onChange={(value) => set('empty', value)} />}
      </div>
    </Dialog>
  );
}
