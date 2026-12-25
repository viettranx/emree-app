import { useRef, useState } from 'react';
import type { Template } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { t } from '../../lib/translate';
import { TemplateChoice } from './template-choice';

type Props = { templates: Template[]; now: string; onChoose: (template: Template) => void; onClose: () => void };

export function TemplateDialog({ templates, now, onChoose, onClose }: Props) {
  const [picked, setPicked] = useState(now);
  const first = useRef<HTMLButtonElement>(null);
  const template = templates.find(({ id }) => id === picked);
  return (
    <Dialog
      title={t('bots.other_title')}
      text={t('bots.other_text')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" disabled={!template} onClick={() => { if (template) onChoose(template); onClose(); }}>{t('bots.other_ok')}</Button>
        </>
      }
    >
      <TemplateChoice templates={templates} value={picked} onChange={setPicked} first={first} />
    </Dialog>
  );
}
