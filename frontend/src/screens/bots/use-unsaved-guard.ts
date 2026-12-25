import { useConfirm, type ConfirmRequest } from '../../components/confirm-dialog';
import { useGuard } from '../../lib/leave-guard';
import { t } from '../../lib/translate';

type Options = {
  dirty: boolean;
  thing: ConfirmRequest['thing'];
  /** Why it cannot be saved as it is, or empty. */
  problem: string;
  /** Answers whether it worked. */
  save: () => Promise<boolean>;
};

/** Asks before the page is left with changes in it. */
export function useUnsavedGuard({ dirty, thing, problem, save }: Options) {
  const confirm = useConfirm();
  useGuard(dirty, async () => {
    const same = { thing, cancelLabel: t('leave.stay') };
    if (problem) return (await confirm({ ...same, title: t('leave.drop_title'), text: problem, confirmLabel: t('leave.drop'), danger: true })) !== null;
    const answer = await confirm({ ...same, title: t('leave.title'), confirmLabel: t('leave.save'), extraLabel: t('leave.drop') });
    if (!answer) return false;
    return answer.extra ?? save();
  });
}
