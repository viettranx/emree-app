import { createContext, useContext, useSyncExternalStore, type ReactNode } from 'react';
import { useAppEvent } from '../../lib/use-app-event';
import type { ReportsState, ReportsStore } from './reports-store';
import type { SessionState } from './session-store';

const Context = createContext<ReportsStore | null>(null);

export function ReportsProvider({ store, children }: { store: ReportsStore; children: ReactNode }) {
  useAppEvent('report.remark', store.session.onRemark);
  useAppEvent('report.assistant', store.onAssistant);
  return <Context value={store}>{children}</Context>;
}

export function useReportsStore(): ReportsStore {
  const store = useContext(Context);
  if (!store) throw new Error('reports need a ReportsProvider');
  return store;
}

/** Reads one part of the state and draws again only when that part changes. */
export function useReports<T>(select: (state: ReportsState) => T): T {
  const store = useReportsStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

/** The same for the open file and its report. */
export function useSession<T>(select: (state: SessionState) => T): T {
  const { session } = useReportsStore();
  return useSyncExternalStore(session.subscribe, () => select(session.state));
}
