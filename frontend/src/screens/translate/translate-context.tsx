import { createContext, useContext, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react';
import type { Languages } from '../../api/localai/internal/api';
import { Store } from '../../lib/store';
import { useAppEvent } from '../../lib/use-app-event';
import { DocumentStore, type DocumentState } from './document-store';
import { TextStore, type TextState } from './text-store';

export type Tab = 'text' | 'document';

/** What the person set on the page. It is remembered while the app is open. */
class ChoiceStore extends Store<{ languages: Languages; draft: string }> {
  constructor() {
    super({ languages: { source: '', target: 'vi' }, draft: '' });
  }
  setLanguages = (languages: Languages) => this.set({ languages });
  setDraft = (draft: string) => this.set({ draft });
}

type Stores = { texts: TextStore; documents: DocumentStore; choices: ChoiceStore };
const Context = createContext<Stores | null>(null);

export function TranslateProvider({ children }: { children: ReactNode }) {
  const [stores] = useState<Stores>(() => ({ texts: new TextStore(), documents: new DocumentStore(), choices: new ChoiceStore() }));
  const { texts, documents } = stores;
  useAppEvent('translate.text', texts.onPiece);
  useAppEvent('translate.text_done', texts.onDone);
  useAppEvent('translate.progress', documents.onProgress);
  useAppEvent('translate.changed', documents.onChanged);
  useEffect(() => void documents.load(), [documents]);
  return <Context value={stores}>{children}</Context>;
}

function useStores(): Stores {
  const stores = useContext(Context);
  if (!stores) throw new Error('translations need a TranslateProvider');
  return stores;
}

export const useTextStore = () => useStores().texts;
export const useDocumentStore = () => useStores().documents;

export function useText(): TextState {
  const store = useTextStore();
  return useSyncExternalStore(store.subscribe, () => store.state.text);
}

/** Reads one part of the documents and draws again only when that part changes. */
export function useDocuments<T>(select: (state: DocumentState) => T): T {
  const store = useDocumentStore();
  return useSyncExternalStore(store.subscribe, () => select(store.state));
}

export const useTranslateChoices = () => useStores().choices;

export function useChoices() {
  const choices = useTranslateChoices();
  const state = useSyncExternalStore(choices.subscribe, () => choices.state);
  return { ...state, setLanguages: choices.setLanguages, setDraft: choices.setDraft };
}
