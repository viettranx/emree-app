import { TriangleAlert } from 'lucide-react';
import type { Problem } from '../../../../api/localai/internal/flow';
import { Button } from '../../../../components/button';
import { Note } from '../../../../components/note';
import { t } from '../../../../lib/translate';
import { useEditor, useEditorStore } from '../editor-context';
import { shownDrawing } from '../editor-store';
import { useSeeNode } from '../see-node';
import { useAssistStore } from './assist-context';

/** What only the person can do, such as choosing a folder. While a draft waits its settings are closed, so the button only shows the node. */
export function ProblemNotes({ problems }: { problems: Problem[] }) {
  const store = useEditorStore();
  const assist = useAssistStore();
  const see = useSeeNode();
  const locked = useEditor((state) => state.locked);
  const cards = useEditor((state) => shownDrawing(state).cards);
  const go = (node: string) => {
    see(node);
    if (!store.state.locked) assist.setOpen(false); // the settings of the node take its place
  };
  return problems.filter((one) => !one.warning).map((one, i) => {
    const title = one.node && cards[one.node]?.title;
    return (
      <Note key={i} tone="warn" icon={TriangleAlert} title={title || t('assist.for_you')}>
        <p className="[overflow-wrap:anywhere]">{one.message_vi}</p>
        {locked && title && <p className="mt-1 text-text-secondary">{t('assist.after_taking')}</p>}
        {title && <Button size="sm" className="mt-2" onClick={() => go(one.node ?? '')}>{t(locked ? 'assist.see_node' : 'assist.open_settings')}</Button>}
      </Note>
    );
  });
}
