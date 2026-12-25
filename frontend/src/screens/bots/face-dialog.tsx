import { useRef, useState } from 'react';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { RadioGroup } from '../../components/radio-group';
import { Segmented } from '../../components/segmented';
import { t } from '../../lib/translate';
import { FACE_GROUPS, FACES, groupOf, pictureOf } from './faces';

const GROUPS = FACE_GROUPS.map((value) => ({ value, label: t(`faces.${value}`) }));

export function FaceDialog({ face, onChoose, onClose }: { face: string; onChoose: (face: string) => void; onClose: () => void }) {
  const [chosen, setChosen] = useState(face);
  const [group, setGroup] = useState(() => groupOf(face));
  const first = useRef<HTMLButtonElement>(null);
  const kind = t(`faces.${group}`);
  return (
    <Dialog
      wide
      title={t('faces.title')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" onClick={() => { onChoose(chosen); onClose(); }}>{t('faces.ok')}</Button>
        </>
      }
    >
      <Segmented label={t('faces.kinds')} options={GROUPS} value={group} onChange={setGroup} />
      <RadioGroup
        label={kind}
        first={first}
        columns={9}
        value={chosen}
        onChange={setChosen}
        className="grid grid-cols-9 gap-2 p-1"
        optionClass="overflow-hidden rounded-xl border-2 border-transparent transition-colors hover:border-text-muted aria-checked:border-accent aria-checked:ring-2 aria-checked:ring-accent/40"
        options={FACES[group].map((name, i) => ({
          value: name,
          label: `${kind} ${i + 1}`,
          content: <img src={pictureOf(name)} alt="" draggable={false} className="aspect-square w-full bg-[#e9e4da] object-cover" />,
        }))}
      />
    </Dialog>
  );
}
