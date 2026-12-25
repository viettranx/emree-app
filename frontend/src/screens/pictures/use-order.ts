import { useState } from 'react';
import { useConfirm } from '../../components/confirm-dialog';
import { CallError } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';

/** Sends an order for a picture. When it names somebody who exists, the person is warned and may go on. wrong is what to say at the words. */
export function useOrder(send: (sure: boolean) => Promise<void>, terms = false) {
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const [wrong, setWrong] = useState('');
  const codeOf = (error: unknown) => (error instanceof CallError ? error.code : '');
  const order = (sure = false) =>
    void run(async () => {
      setWrong('');
      try {
        await send(sure).catch(async (error: unknown) => {
          if (codeOf(error) !== 'picture_real_person') throw error;
          const yes = await confirm({ title: t('picture.real_title'), text: `${t('picture.real_text')}${terms ? ` ${t('picture.real_terms')}` : ''}`, confirmLabel: t('picture.real_yes') });
          if (yes) await send(true);
        });
      } catch (error) {
        if (codeOf(error) !== 'picture_refused') throw error;
        setWrong((error as CallError).message);
      }
    });
  return { ordering: busy, wrong, forgive: () => setWrong(''), order };
}
