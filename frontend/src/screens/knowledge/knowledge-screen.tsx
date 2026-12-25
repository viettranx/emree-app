import { Loading } from '../../components/call-state';
import { PagePanel } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { useKnowledge } from './knowledge-context';
import { KnowledgeList } from './knowledge-list';
import { KNOWLEDGE_LIST, type KnowledgeView } from './knowledge-view';
import { SetPage } from './set-page';

type Props = { view: KnowledgeView; onOpen: (view: KnowledgeView) => void };

export function KnowledgeScreen({ view, onOpen }: Props) {
  const list = useKnowledge((state) => state.list);
  const back = () => onOpen(KNOWLEDGE_LIST);
  if (view.name === 'list' || list.status === 'failed') return <KnowledgeList onOpen={(id) => onOpen({ name: 'set', id })} />;
  if (list.status === 'loading') return <PagePanel title={t('nav.knowledge')} onBack={back}><Loading /></PagePanel>;
  const set = list.data.find(({ id }) => id === view.id);
  // One that is gone leads back to those that are left.
  return set ? <SetPage key={set.id} set={set} onBack={back} /> : <KnowledgeList onOpen={(id) => onOpen({ name: 'set', id })} />;
}
