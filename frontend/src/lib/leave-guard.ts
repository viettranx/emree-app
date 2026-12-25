import { createContext, use, useCallback, useEffect, useEffectEvent, useMemo, useRef } from 'react';

/** Asks whether the page may be left. */
type Guard = () => Promise<boolean>;
type Leaving = {
  /** Every way to another page goes through here. */
  leave: (go: () => void) => void;
  /** Sets who is asked. Returns how to end that. */
  register: (guard: Guard) => () => void;
};

export const LeaveGuard = createContext<Leaving>({ leave: (go) => go(), register: () => () => {} });

/** For the part of the app that changes pages: it gives the context value to those below. */
export function useLeaving(): Leaving {
  const guard = useRef<Guard | null>(null);
  const asking = useRef(false);

  const leave = useCallback((go: () => void) => {
    if (!guard.current) return go();
    if (asking.current) return;
    asking.current = true;
    void guard.current()
      .then((yes) => yes && go())
      .finally(() => (asking.current = false));
  }, []);
  const register = useCallback((mine: Guard) => {
    guard.current = mine;
    return () => {
      if (guard.current === mine) guard.current = null;
    };
  }, []);
  return useMemo(() => ({ leave, register }), [leave, register]); // a context value
}

export const useLeave = () => use(LeaveGuard).leave;

/** While `active`, `ask` decides whether the page may be left. */
export function useGuard(active: boolean, ask: Guard) {
  const { register } = use(LeaveGuard);
  const current = useEffectEvent(ask);
  useEffect(() => (active ? register(() => current()) : undefined), [active, register]);
}
