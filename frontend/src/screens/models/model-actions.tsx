import { Box, Check, Download, Sparkles, Trash2 } from 'lucide-react';
import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { IconButton } from '../../components/icon-button';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useModelsStore } from './models-context';

/** The kinds of work this version has models for. */
export type Role = 'chat' | 'translate' | 'speech' | 'ocr';

type Props = { model: Model; role: Role; /** The one the app suggests gets the big button. */ prominent?: boolean };

/** What can be done with a model that is not on its way: get it, or use and delete it. Nothing for one that cannot run or be fetched. */
export function ModelActions({ model, role, prominent = false }: Props) {
  const store = useModelsStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const { id, name, size, installed, offered } = model;
  const locked = model.fit.status === Status.Locked;

  if (!installed) {
    if (locked || !offered) return null;
    const label = prominent ? t('models.get_size', { size: formatBytes(size) }) : t('models.get');
    return <Button size={prominent ? 'md' : 'sm'} variant={prominent ? 'primary' : 'secondary'} icon={Download} loading={busy} onClick={() => void run(() => store.download(id))}>{label}</Button>;
  }

  const remove = async () => {
    const yes = await confirm({
      title: t('models.remove_title'),
      text: t('models.remove_text'),
      thing: { icon: Box, title: name, detail: t('models.remove_frees', { size: formatBytes(size) }) },
      confirmLabel: t('models.remove_ok'),
      danger: true,
    });
    if (yes) void run(() => store.remove(id), t('models.removed', { name }));
  };
  return (
    <>
      {!model.used_for.includes(role) && !locked && !model.broken && (
        <Button size="sm" icon={Check} disabled={busy} onClick={() => void run(() => store.useFor(role, id))}>{t(`models.use_${role}`)}</Button>
      )}
      {model.chosen_for.includes(role) && (
        <Button size="sm" icon={Sparkles} disabled={busy} data-tip={t('models.auto_tip')} onClick={() => void run(() => store.useFor(role, ''))}>{t('models.auto')}</Button>
      )}
      <IconButton size="sm" icon={Trash2} label={t('models.remove', { name })} disabled={busy} onClick={() => void remove()} />
    </>
  );
}
