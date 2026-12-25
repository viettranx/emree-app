import { FolderPlus } from 'lucide-react';
import { Access, type Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { Note } from '../../components/note';
import { Segmented } from '../../components/segmented';
import { t } from '../../lib/translate';
import { useFolders } from '../../lib/use-folders';
import { FolderChoice } from './folder-choice';

const LEVELS = [Access.None, Access.Read, Access.Write] as const;
type Level = (typeof LEVELS)[number];

type Props = { bot: Bot; onEdit: (change: Partial<Bot>) => void };

/** Whether an assistant may open files by itself, and in which of the allowed folders. */
export function FilesAccess({ bot: { access, folders }, onEdit }: Props) {
  const level: Level = LEVELS.find((one) => one === access) ?? Access.None;
  return (
    <div className="mt-4 flex flex-col gap-2.5 border-t border-border pt-4">
      <p className="text-[13px] font-medium text-text-secondary">{t('bots.files')}</p>
      <Segmented label={t('bots.files')} options={LEVELS.map((value) => ({ value, label: t(`bots.files_${value}`) }))} value={level} onChange={(next) => onEdit({ access: next })} />
      <p className="text-[13px] text-text-secondary">{t(`bots.files_${level}_text`)}</p>
      {level !== Access.None && <Folders chosen={folders} onChange={(next) => onEdit({ folders: next })} />}
    </div>
  );
}

function Folders({ chosen, onChange }: { chosen: string[]; onChange: (chosen: string[]) => void }) {
  const { state, reload, add, adding } = useFolders();
  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={reload} />;
  const addMore = async () => {
    const fresh = await add();
    // With a choice of its own the assistant would not get the folder that was added for it.
    if (chosen.length && fresh.length) onChange([...chosen, ...fresh]);
  };
  if (state.data.length === 0) {
    return (
      <Note tone="muted" icon={FolderPlus} action={<Button size="sm" variant="primary" loading={adding} onClick={() => void addMore()}>{t('bots.folders_first_ok')}</Button>}>
        {t('bots.folders_first')}
      </Note>
    );
  }
  return (
    <>
      <FolderChoice folders={state.data} chosen={chosen} onChange={onChange} />
      <div><Button size="sm" icon={FolderPlus} loading={adding} onClick={() => void addMore()}>{t('folders.add')}</Button></div>
    </>
  );
}
