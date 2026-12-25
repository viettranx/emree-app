import type { Added } from '../../api/localai/internal/api';
import { useToast } from '../../components/toast';
import { messageOf } from '../../lib/call';
import { t } from '../../lib/translate';
import { useKnowledgeStore } from './knowledge-context';

/** Lets the person choose documents for a set, and says what became of them, also when they are on another page by then. */
export function useAddDocuments(set: string) {
  const store = useKnowledgeStore();
  const toast = useToast();
  return async () => {
    try {
      const added = await store.add(set);
      if (added) toast(tellAdded(added), added.sources.some(({ error }) => !error) || added.known.length ? 'ok' : 'err');
    } catch (error) {
      toast(messageOf(error), 'err');
    }
  };
}

export function tellAdded({ sources, known }: Added): string {
  const failed = sources.filter(({ error }) => error).length;
  const good = sources.length - failed;
  return [
    good && t('knowledge.added', { n: String(good) }),
    known.length && t('knowledge.known', { n: String(known.length) }),
    failed && t('knowledge.unreadable', { n: String(failed) }),
  ].filter(Boolean).join(' ');
}
