import { Check, RefreshCw, Zap } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { DriverService } from '../../api/localai/internal/api';
import { State, Status } from '../../api/localai/internal/cuda';
import { Button } from '../../components/button';
import { ProgressBar } from '../../components/progress-bar';
import { unwrap } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAppEvent } from '../../lib/use-app-event';

const ROOM = 4; // times the download, as in internal/cuda

/** The faster engine for an NVIDIA card, which the app fetches by itself. Nothing is shown on other computers. */
export function FasterEngine() {
  const [now, setNow] = useState(new Status());
  useAppEvent('cuda.state', setNow);
  const look = useCallback(() => unwrap(DriverService.Engine(), new Status()).then(setNow, () => {}), []);
  useEffect(() => void look(), [look]);
  const { state, done, size } = now;

  if (state === State.None) return null;
  if (state === State.Ready) {
    return <p className="flex items-center gap-2 px-1 text-[13px] text-text-secondary"><Check className="size-4 text-success" aria-hidden />{t('faster.ready')}</p>;
  }
  const stuck = state === State.Failed || state === State.NoRoom;
  const text = state === State.NoRoom ? t('faster.no_room_text', { size: formatBytes(size * ROOM) }) : t(stuck ? 'faster.failed_text' : 'faster.fetching_text');
  return (
    <section aria-label={t(`faster.${state}`)} className="flex items-center gap-3.5 rounded-xl border border-border bg-surface-primary px-4 py-3.5">
      <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent/12 text-accent"><Zap className="size-5" aria-hidden /></span>
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{t(`faster.${state}`)}</b>
        <p className="text-[13px] text-text-secondary">{text}</p>
        {!stuck && (
          <div className="mt-2 flex items-center gap-3">
            <div className="min-w-0 flex-1"><ProgressBar label={t(`faster.${state}`)} percent={state === State.Fetching ? Math.floor((done / size) * 100) : null} /></div>
            {state === State.Fetching && <span className="shrink-0 text-caption tabular-nums text-text-secondary">{formatBytes(done)}/{formatBytes(size)}</span>}
          </div>
        )}
      </div>
      {stuck && <Button size="sm" icon={RefreshCw} onClick={() => void DriverService.FetchEngine()}>{t('common.retry')}</Button>}
    </section>
  );
}
