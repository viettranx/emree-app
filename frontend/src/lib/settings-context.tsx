import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react';
import { SettingsService } from '../api/localai/internal/api';
import { useToast } from '../components/toast';
import { messageOf, unwrap } from './call';
import { setTimeZone } from './time-zone';
import { useAppEvent } from './use-app-event';
import { useCall, type CallState } from './use-call';

type Values = Record<string, unknown>;
type Settings = { state: CallState<Values>; save: (key: string, value: unknown) => Promise<void>; reload: () => Promise<void> };

const Context = createContext<Settings | null>(null);
const loadAll = () => unwrap<Values>(SettingsService.GetAll(), {});

export function SettingsProvider({ children }: { children: ReactNode }) {
  const toast = useToast();
  const { state, reload, change } = useCall(loadAll);
  const [pending, setPending] = useState<Record<string, { value: unknown }>>({});
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  useAppEvent('settings.changed', reload);

  // The control moves at once. A refused value is dropped again, which puts the control back.
  const save = useCallback(
    async (key: string, value: unknown) => {
      const mine = { value };
      setPending((now) => ({ ...now, [key]: mine }));
      // One at a time: Go may otherwise finish two quick changes in the wrong order.
      const saving = queue.current.then(() => unwrap(SettingsService.Set(key, value), false));
      queue.current = saving.catch(() => undefined);
      try {
        await saving;
        change((values) => ({ ...values, [key]: value }));
      } catch (error) {
        toast(messageOf(error), 'err');
      }
      setPending((now) => {
        if (now[key] !== mine) return now;
        const { [key]: _done, ...rest } = now;
        return rest;
      });
    },
    [change, toast],
  );

  // Stable value: every screen reads this context.
  const value = useMemo<Settings>(() => {
    if (state.status !== 'ready') return { state, save, reload };
    const shown = { ...state.data };
    for (const [key, change] of Object.entries(pending)) shown[key] = change.value;
    setTimeZone(shown['app.timezone']); // before anything below writes a time
    return { state: { status: 'ready', data: shown }, save, reload };
  }, [state, pending, save, reload]);

  return <Context value={value}>{children}</Context>;
}

export function useSettings(): Settings {
  const settings = useContext(Context);
  if (!settings) throw new Error('useSettings needs a SettingsProvider');
  return settings;
}

/** useSetting reads one value; undefined until the settings are loaded. */
export function useSetting(key: string): unknown {
  const { state } = useSettings();
  return state.status === 'ready' ? state.data[key] : undefined;
}
