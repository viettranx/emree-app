import { useConfirm } from '../../components/confirm-dialog';
import { t } from '../../lib/translate';
import { useChatStore } from '../chat/chat-context';
import { isBlank } from '../chat/draft';
import { hasUnused } from '../pictures/pictures-store';
import { usePicturesStore } from '../pictures/pictures-context';
import { useReportsStore } from '../reports/reports-context';
import { useSpeakStore } from '../speak/speak-context';
import { useTranslateChoices } from '../translate/translate-context';
import { useWorkflowsStore } from '../workflows/workflows-context';

/** What is typed or opened on other pages lives only as long as the page does. When there is any, the person is asked before it is loaded again. */
export function useAskBeforeReload(): () => Promise<boolean> {
  const confirm = useConfirm();
  const chat = useChatStore();
  const pictures = usePicturesStore();
  const reports = useReportsStore();
  const speak = useSpeakStore();
  const translate = useTranslateChoices();
  const workflows = useWorkflowsStore();
  return async () => {
    const something =
      [...chat.drafts.values()].some((draft) => !isBlank(draft)) ||
      hasUnused(pictures.state) ||
      reports.state.view.name !== 'library' ||
      !!speak.state.order.text.trim() ||
      !!translate.state.draft.trim() ||
      Object.values(workflows.state.forms).some((form) => Object.keys(form).length > 0);
    return !something || !!(await confirm({ title: t('general.language_title'), text: t('general.language_text'), confirmLabel: t('general.language_ok') }));
  };
}
