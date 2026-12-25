import { useState } from 'react';
import { SystemService } from '../api/localai/internal/api';
import { messageOf, unwrap } from '../lib/call';
import { t } from '../lib/translate';
import { Button } from './button';
import { useToast } from './toast';

/** Really ends the app; closing the window only hides it. */
export function QuitButton() {
  const toast = useToast();
  const [quitting, setQuitting] = useState(false);
  const quit = async () => {
    setQuitting(true); // stays on after success: the window goes away a moment later
    try {
      await unwrap(SystemService.Quit(), false);
    } catch (error) {
      toast(messageOf(error), 'err');
      setQuitting(false);
    }
  };
  return <Button variant="primary" loading={quitting} onClick={quit}>{t('common.quit')}</Button>;
}
