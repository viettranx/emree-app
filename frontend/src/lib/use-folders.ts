import { useState } from 'react';
import { FilesService, type Folder } from '../api/localai/internal/api';
import type { Bot } from '../api/localai/internal/bots';
import { Mode } from '../api/localai/internal/files';
import { useToast } from '../components/toast';
import { messageOf, unwrap } from './call';
import { t } from './translate';
import { useAppEvent } from './use-app-event';
import { useCall } from './use-call';

const loadFolders = () => unwrap<Folder[]>(FilesService.CheckGrants(), []);

/** The folders the person allowed, always as they are now. */
export function useFolders() {
  const toast = useToast();
  const { state, reload } = useCall(loadFolders);
  const [adding, setAdding] = useState(false);
  useAppEvent('grants.changed', reload);

  /** Runs a change and reloads the list. Go answers false when the person cancelled the system's dialog. */
  const run = async (change: () => ReturnType<typeof FilesService.RevokeGrant>, done: string): Promise<boolean> => {
    let changed = false;
    try {
      changed = await unwrap(change(), false);
      if (!changed) return false;
      toast(done);
    } catch (error) {
      toast(messageOf(error), 'err');
    }
    await reload();
    return changed;
  };

  /** Lets the person allow one more. Answers with the ids that are new. */
  const add = async (): Promise<string[]> => {
    const before = state.status === 'ready' ? state.data.map(({ id }) => id) : [];
    setAdding(true);
    try {
      if (!(await run(() => FilesService.PickAndGrantFolder(Mode.ReadWrite), t('folders.added')))) return [];
      const now = await loadFolders().catch(() => []); // the page shows by itself that the list cannot be read
      return now.map(({ id }) => id).filter((id) => !before.includes(id));
    } finally {
      setAdding(false);
    }
  };
  return { state, reload, run, add, adding };
}

/** The folders this assistant may open: the ones chosen for it, or all when none is chosen. */
export const foldersOf = (folders: Folder[], bot: Pick<Bot, 'folders'>) => (bot.folders.length ? folders.filter(({ id }) => bot.folders.includes(id)) : folders);
