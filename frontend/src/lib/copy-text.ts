import { Clipboard } from '@wailsio/runtime';
import { useCallback } from 'react';
import { useToast } from '../components/toast';
import { t } from './translate';

/** Copies through the app: the page's own clipboard is not available on every system's web view. */
export function useCopyText() {
  const toast = useToast();
  return useCallback(
    async (text: string) => {
      try {
        await Clipboard.SetText(text);
        toast(t('chat.copied'));
      } catch {
        toast(t('chat.copy_failed'), 'err');
      }
    },
    [toast],
  );
}
