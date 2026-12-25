import { useCallback, useEffect, useRef, useState } from 'react';
import { messageOf } from './call';

export type CallState<T> = { status: 'loading' } | { status: 'failed'; message: string } | { status: 'ready'; data: T };

/**
 * useCall loads data from Go when the component appears. `call` must keep its identity between renders.
 * A reload leaves the old data on screen until the new answer is in, and only the newest answer counts.
 */
export function useCall<T>(call: () => Promise<T>) {
  const [state, setState] = useState<CallState<T>>({ status: 'loading' });
  const newest = useRef(0);

  const reload = useCallback(async () => {
    const mine = ++newest.current;
    let next: CallState<T>;
    try {
      next = { status: 'ready', data: await call() };
    } catch (error) {
      next = { status: 'failed', message: messageOf(error) };
    }
    if (mine === newest.current) setState(next);
  }, [call]);

  useEffect(() => {
    void reload();
    return () => {
      newest.current++;
    };
  }, [reload]);

  const change = useCallback((edit: (data: T) => T) => {
    setState((now) => (now.status === 'ready' ? { status: 'ready', data: edit(now.data) } : now));
  }, []);

  return { state, reload, change };
}
