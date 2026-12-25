import { Check, Eye, Folder as FolderIcon, FolderPlus, FolderX, Pencil, Unplug } from 'lucide-react';
import { useRef } from 'react';
import { FilesService, type Folder } from '../../api/localai/internal/api';
import { Mode, State } from '../../api/localai/internal/files';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { Empty } from '../../components/empty';
import { ListRow } from '../../components/list-row';
import { Menu } from '../../components/menu';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { useFolders } from '../../lib/use-folders';

export function FoldersSection() {
  const confirm = useConfirm();
  const { state, reload, run, add, adding } = useFolders();
  const addButton = useRef<HTMLButtonElement>(null);

  const setMode = (folder: Folder, mode: Mode.Read | Mode.ReadWrite) =>
    run(() => FilesService.SetGrantMode(folder.id, mode), t(`folders.now_${mode}`));

  const remove = async (folder: Folder) => {
    const yes = await confirm({
      title: t('folders.remove_title'),
      text: t('folders.remove_text'),
      thing: { icon: FolderIcon, title: folder.name, detail: folder.place },
      confirmLabel: t('folders.remove'),
      danger: true,
    });
    if (!yes) return;
    await run(() => FilesService.RevokeGrant(folder.id), t('folders.removed'));
    // The row and its menu button are gone; keep the keyboard on this page.
    addButton.current?.focus();
  };

  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={reload} />;
  const addNew = <Button ref={addButton} variant="primary" icon={FolderPlus} loading={adding} onClick={() => void add()}>{t('folders.add')}</Button>;
  return (
    <>
      <p className="text-text-secondary">{t('folders.intro')}</p>
      {state.data.length === 0 ? (
        <Empty icon={FolderIcon} title={t('folders.empty_title')} text={t('folders.empty_text')} action={addNew} />
      ) : (
        <>
          <Card>
            {state.data.map((folder) => (
              <FolderRow key={folder.id} folder={folder} onMode={(mode) => void setMode(folder, mode)} onRemove={() => void remove(folder)} />
            ))}
          </Card>
          <div>{addNew}</div>
        </>
      )}
    </>
  );
}

type RowProps = { folder: Folder; onMode: (mode: Mode.Read | Mode.ReadWrite) => void; onRemove: () => void };

function FolderRow({ folder, onMode, onRemove }: RowProps) {
  const writable = folder.mode === Mode.ReadWrite;
  const usable = folder.state === State.OK;
  return (
    <ListRow
      icon={usable ? FolderIcon : FolderX}
      tone={!usable ? 'warn' : writable ? 'accent' : 'muted'}
      title={folder.name}
      detail={<>{folder.place} <span className="whitespace-nowrap">· {t(writable ? 'folders.mode_read_write' : 'folders.mode_read')}</span></>}
    >
      {usable ? (
        <StateIcon icon={Check} tone="ready" label={t('folders.state_ok')} />
      ) : (
        <StateIcon icon={Unplug} tone="slow" label={t('folders.state_missing')} />
      )}
      <Menu
        label={t('common.more', { name: folder.name })}
        items={[
          writable
            ? { label: t('folders.read_only'), icon: Eye, onSelect: () => onMode(Mode.Read) }
            : { label: t('folders.allow_write'), icon: Pencil, onSelect: () => onMode(Mode.ReadWrite) },
          { label: t('folders.remove'), icon: FolderX, onSelect: onRemove, separated: true },
        ]}
      />
    </ListRow>
  );
}
