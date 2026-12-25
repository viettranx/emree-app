import { useCallback, useEffect, useState } from 'react';
import { UpdateService } from '../api/localai/internal/api';
import { State, type Status } from '../api/localai/internal/update';
import { CallError, messageOf, unwrap } from './call';
import { useAppEvent } from './use-app-event';

/** The version of the app and what is known about a newer one. now is null until Go has answered. It may be on its way already, asked for on another page. */
export function useUpdate() {
  const [now, setNow] = useState<Status | null>(null);
  const [why, setWhy] = useState('');
  const [checking, setChecking] = useState(false);
  const [checked, setChecked] = useState(false);
  useAppEvent('update.state', setNow);
  useEffect(() => void unwrap(UpdateService.Status(), null).then(setNow, () => {}), []);

  const attempt = useCallback(async (work: () => Promise<unknown>) => {
    setWhy('');
    try {
      await work();
      return true;
    } catch (error) {
      const code = error instanceof CallError ? error.code : '';
      if (code !== 'stopped' && code !== 'update_busy') setWhy(messageOf(error));
      return false;
    }
  }, []);
  const check = async () => {
    setChecking(true);
    setChecked(await attempt(async () => setNow(await unwrap(UpdateService.Check(), null))));
    setChecking(false);
  };
  const fetch = () => {
    setNow((old) => old && { ...old, state: State.Fetching, done: 0 });
    return attempt(() => unwrap(UpdateService.Fetch(), false));
  };
  return { now, why, checking, checked, check, fetch, stop: () => void UpdateService.Stop(), install: () => attempt(() => unwrap(UpdateService.Install(), false)), openPage: () => void UpdateService.OpenPage() };
}
