import { TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { useDeleteAllData } from '../delete-data/delete-data-provider';

export function DataDelete() {
  const confirm = useConfirm();
  const deleteAll = useDeleteAllData();
  const [refused, setRefused] = useState<string | null>(null);

  const ask = async () => {
    setRefused(null);
    const yes = await confirm({
      title: t('data.delete_confirm_title'),
      text: t('data.delete_confirm_text'),
      mustTick: t('data.delete_must'),
      confirmLabel: t('data.delete_confirm'),
      danger: true,
    });
    if (yes) setRefused(await deleteAll());
  };

  return (
    <>
      {refused && <Note tone="err" icon={TriangleAlert}>{refused}</Note>}
      <Card title={t('data.delete_title')}>
        <div className="flex items-center gap-4">
          <p className="min-w-0 flex-1 text-text-secondary">{t('data.delete_text')}</p>
          <Button size="sm" variant="danger" onClick={ask}>{t('data.delete')}</Button>
        </div>
      </Card>
    </>
  );
}
