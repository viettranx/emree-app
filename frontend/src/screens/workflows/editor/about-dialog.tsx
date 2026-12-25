import { useRef, useState } from 'react';
import { Button } from '../../../components/button';
import { Dialog } from '../../../components/dialog';
import { TextArea } from '../../../components/text-area';
import { lettersOver } from '../../../lib/count-letters';
import { t } from '../../../lib/translate';
import { useEditorStore } from './editor-context';

const MOST = 2000;

/** One line about what a workflow is for, as it stands on its card. */
export function AboutDialog({ onClose }: { onClose: () => void }) {
  const store = useEditorStore();
  const [about, setAbout] = useState(store.graph.about ?? '');
  const cancel = useRef<HTMLButtonElement>(null);
  const done = () => {
    store.edit((graph) => ({ ...graph, about: about.trim() }));
    onClose();
  };
  return (
    <Dialog title={t('flow.about')} first={cancel} onClose={onClose} footer={<><Button ref={cancel} onClick={onClose}>{t('common.cancel')}</Button><Button variant="primary" disabled={lettersOver(about, MOST) > 0} onClick={done}>{t('flow.rename_ok')}</Button></>}>
      <div className="text-text-primary"><TextArea label={t('flow.about_label')} value={about} most={MOST} rows={3} onChange={setAbout} /></div>
    </Dialog>
  );
}
