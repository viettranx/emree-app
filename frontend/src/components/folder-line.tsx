import type { Folder } from '../api/localai/internal/api';
import { Mode, State } from '../api/localai/internal/files';
import { t } from '../lib/translate';

/** An allowed folder in words: its name, where it is, and what is not possible there. */
export function FolderLine({ folder: { name, place, mode, state } }: { folder: Folder }) {
  return (
    <span className="block min-w-0 flex-1 text-[13px] leading-5 [overflow-wrap:anywhere]">
      <b className="font-semibold">{name}</b>
      {mode === Mode.Read && <span className="whitespace-nowrap text-warning-text"> · {t('folders.mode_read')}</span>}
      <span className="block text-caption text-text-secondary">{state === State.OK ? place : t('folders.state_missing')}</span>
    </span>
  );
}
