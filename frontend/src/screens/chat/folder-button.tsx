import { Folder as FolderIcon, FolderOpen, FolderPlus, Settings } from 'lucide-react';
import { use, useRef, useState } from 'react';
import { BotsService, type Folder } from '../../api/localai/internal/api';
import { Access, Bot } from '../../api/localai/internal/bots';
import { Mode } from '../../api/localai/internal/files';
import { FolderLine } from '../../components/folder-line';
import { IconButton } from '../../components/icon-button';
import { MenuList } from '../../components/menu';
import { unwrap } from '../../lib/call';
import { cn } from '../../lib/class-names';
import { OpenFolders } from '../../lib/open-folders';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { foldersOf, useFolders } from '../../lib/use-folders';

const NAMED = 3;

function namesOf(folders: Folder[], readOnly: boolean): string {
  const names = folders.slice(0, NAMED).map(({ name, mode }) => (readOnly || mode === Mode.Read ? t('chat.folders_read', { name }) : name)).join(', ');
  return folders.length > NAMED ? t('chat.folders_and_more', { names, n: String(folders.length - NAMED) }) : names;
}

/** Beside the message: which folders this assistant can open, and the way to allow more. Nothing for one that opens none. */
export function FolderButton({ bot }: { bot: Bot }) {
  return bot.access === Access.Read || bot.access === Access.Write ? <Folders bot={bot} /> : null;
}

function Folders({ bot }: { bot: Bot }) {
  const { state, add, adding } = useFolders();
  const { run } = useAction();
  const openSettings = use(OpenFolders);
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const folders = state.status === 'ready' ? foldersOf(state.data, bot) : [];
  const tip = folders.length ? t('chat.folders_can', { names: namesOf(folders, bot.access === Access.Read) }) : t(state.status === 'ready' ? 'chat.folders_none' : 'chat.folders');

  const addMore = async () => {
    const fresh = await add();
    // An assistant with a choice of its own would not get the folder that was added for it.
    if (bot.folders.length && fresh.length) await run(async () => void (await unwrap(BotsService.SaveBot(new Bot({ ...bot, folders: [...bot.folders, ...fresh] })), bot)));
  };
  return (
    <>
      <IconButton
        ref={trigger}
        icon={FolderOpen}
        label={t('chat.folders')}
        data-tip={tip}
        aria-description={tip}
        aria-haspopup="menu"
        aria-expanded={open}
        disabled={adding}
        className={cn(folders.length > 0 && 'text-accent!')}
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => setOpen(!open)}
      />
      {open && (
        <MenuList
          label={t('chat.folders')}
          trigger={trigger}
          onClose={(returnFocus) => {
            setOpen(false);
            if (returnFocus) trigger.current?.focus();
          }}
          head={
            <div className="mb-1 border-b border-border px-2.5 pb-2 pt-1.5">
              <p className="text-caption font-medium text-text-secondary">{t('chat.folders')}</p>
              <ul className="mt-1.5 flex max-h-52 flex-col gap-1.5 overflow-y-auto">
                {folders.map((folder) => (
                  <li key={folder.id} className="flex items-start gap-2">
                    <FolderIcon className="mt-[3px] size-3.5 shrink-0 text-accent" aria-hidden />
                    <FolderLine folder={folder} />
                  </li>
                ))}
                {state.status === 'ready' && folders.length === 0 && <li className="text-[13px]">{t('chat.folders_none_short')}</li>}
                {state.status === 'failed' && <li className="text-[13px]">{state.message}</li>}
              </ul>
            </div>
          }
          items={[
            { label: t('folders.add'), icon: FolderPlus, onSelect: () => void addMore() },
            { label: t('chat.folders_settings'), icon: Settings, onSelect: openSettings },
          ]}
        />
      )}
    </>
  );
}
