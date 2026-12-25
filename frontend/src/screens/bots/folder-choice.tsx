import { Folder as FolderIcon } from 'lucide-react';
import type { Folder } from '../../api/localai/internal/api';
import { Checkbox } from '../../components/checkbox';
import { FolderLine } from '../../components/folder-line';
import { Segmented } from '../../components/segmented';
import { t } from '../../lib/translate';

type Props = { folders: Folder[]; /** Ids. Empty means all. */ chosen: string[]; onChange: (chosen: string[]) => void };

/** All allowed folders, or some of them. */
export function FolderChoice({ folders, chosen, onChange }: Props) {
  const picks = chosen.length > 0;
  const ticked = folders.filter(({ id }) => chosen.includes(id)).map(({ id }) => id); // without those that are no longer allowed
  const tick = (id: string, on: boolean) => onChange(folders.map((folder) => folder.id).filter((one) => (one === id ? on : ticked.includes(one))));
  return (
    <>
      <Segmented
        label={t('bots.folders')}
        options={[{ value: 'all', label: t('bots.folders_all') }, { value: 'picked', label: t('bots.folders_picked') }]}
        value={picks ? 'picked' : 'all'}
        // Begins with every box ticked: none would mean all of them again.
        onChange={(value) => onChange(value === 'all' ? [] : folders.map(({ id }) => id))}
      />
      <ul aria-label={t('bots.folders')} className="flex max-h-64 flex-col overflow-y-auto rounded-xl border border-border px-3 py-1">
        {folders.map((folder) => (
          <li key={folder.id} className="border-t border-border py-1 first:border-t-0">
            {picks ? (
              <Checkbox
                label={<FolderLine folder={folder} />}
                checked={ticked.includes(folder.id)}
                disabled={ticked.length === 1 && ticked[0] === folder.id}
                onChange={(on) => tick(folder.id, on)}
              />
            ) : (
              <div className="flex items-start gap-2.5 py-1.5">
                <FolderIcon className="mt-0.5 size-[18px] shrink-0 text-accent" aria-hidden />
                <FolderLine folder={folder} />
              </div>
            )}
          </li>
        ))}
      </ul>
      {picks && ticked.length < 2 && <p className="text-caption text-text-secondary">{t(ticked.length ? 'bots.folders_last' : 'bots.folders_gone')}</p>}
    </>
  );
}
