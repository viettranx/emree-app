import { CircleAlert, LoaderCircle } from 'lucide-react';
import type { FashionPack } from '../../api/localai/internal/api';
import { State } from '../../api/localai/internal/downloads';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { ProgressBar } from '../../components/progress-bar';
import { t } from '../../lib/translate';
import { DownloadPanel } from '../models/download-panel';
import { percentOf } from '../models/download-text';
import { useModels } from '../models/models-context';

/** What the pages need to know of a pack, whatever it is for. */
export type Pack = Pick<FashionPack, 'id' | 'name' | 'size' | 'unpacking' | 'broken' | 'download'>;

function useProgress(pack: Pack) {
  const moving = useModels((state) => state.progress[pack.id]) ?? pack.download;
  return moving && moving.state !== State.Cancelled && moving.state !== State.Done ? moving : null;
}

/** It is on its way here, or did not make it. */
export function usePackBusy(pack: Pack): boolean {
  return useProgress(pack) !== null || pack.unpacking || pack.broken;
}

export function PackState({ pack, title, named = false, busy, onAgain }: { pack: Pack; title: string; /** Nothing else on the page says what is fetched. */ named?: boolean; busy: boolean; onAgain: () => void }) {
  const progress = useProgress(pack);
  return (
    <>
      {pack.unpacking && (
        <Card title={named ? title : undefined}>
          <div className="mb-2.5 flex items-center gap-2.5" role="status">
            <LoaderCircle className="size-4 shrink-0 animate-spin text-accent" aria-hidden />
            <b className="min-w-0 flex-1 font-semibold">{t('fashion.pack_unpacking')}</b>
            <span className="text-[13px] text-text-secondary">{t('fashion.pack_minute')}</span>
          </div>
          <p className="text-[13px] text-text-secondary">{t('fashion.pack_unpacking_text')}</p>
        </Card>
      )}
      {pack.broken && !pack.unpacking && (
        <Note tone="err" icon={CircleAlert} title={t('fashion.pack_broken')} action={<Button size="sm" disabled={busy} onClick={onAgain}>{t('fashion.pack_again')}</Button>}>{t('fashion.pack_broken_text')}</Note>
      )}
      {progress && (
        <Card title={named ? title : undefined}>
          <ProgressBar label={title} percent={percentOf(progress)} resting={progress.state !== State.Running} />
          <div className="mt-3"><DownloadPanel model={pack} progress={progress} /></div>
        </Card>
      )}
    </>
  );
}
