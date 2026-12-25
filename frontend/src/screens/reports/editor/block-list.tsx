import { Plus } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../../components/button';
import { t } from '../../../lib/translate';
import type { Change } from '../report-api';
import { BlockRow } from './block-row';
import { useDraft } from './editor-context';

type Props = { locked: boolean; onChoose: (id: string) => void; onChange: (change: Change) => void };

/** The parts of the report from top to bottom. What the file cannot fill stays in the list and says why. */
export function BlockList({ locked, onChoose, onChange }: Props) {
  const blocks = useDraft((state) => state.draft.blocks);
  const chosen = useDraft((state) => state.chosen);
  const [dragged, setDragged] = useState('');
  const [over, setOver] = useState('');
  const move = (block: string, to: number) => onChange({ op: 'move', block, value: '', to });
  const end = () => {
    setDragged('');
    setOver('');
  };
  return (
    <>
      <ul aria-label={t('report.parts')} className="flex flex-col gap-0.5" onDragEnd={end}>
        {blocks.map((block, i) => (
          <BlockRow
            key={block.id}
            block={block}
            chosen={block.id === chosen}
            locked={locked}
            first={i === 0}
            last={i === blocks.length - 1}
            dragged={block.id === dragged}
            target={block.id === over && dragged !== '' && dragged !== block.id}
            onChoose={() => onChoose(block.id)}
            onMove={(by) => move(block.id, i + by)}
            onHide={() => onChange({ op: block.hidden ? 'show' : 'hide', block: block.id, value: '', to: 0 })}
            onTitle={(value) => onChange({ op: 'title', block: block.id, value, to: 0 })}
            onDrag={() => setDragged(block.id)}
            onOver={() => dragged && setOver(block.id)}
            onDrop={() => { if (dragged && dragged !== block.id) move(dragged, i); end(); }}
          />
        ))}
      </ul>
      <div className="px-1 pt-2"><Button size="sm" icon={Plus} disabled={locked} onClick={() => onChange({ op: 'add', block: chosen, value: '', to: 0 })}>{t('report.add_chart')}</Button></div>
    </>
  );
}
