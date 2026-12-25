import { Download, Puzzle, X } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { formatBytes } from '../lib/format';
import { t } from '../lib/translate';
import { useFFmpeg } from '../lib/use-ffmpeg';
import { Button } from './button';
import { IconButton } from './icon-button';
import { ProgressBar } from './progress-bar';

/** Offers the program for recordings that the system cannot read. It may be on its way already, asked for on another page. */
export function FFmpegCard({ onReady }: { onReady: () => void }) {
  const { now, why, fetch, stop } = useFFmpeg();
  const told = useRef(false);
  const ready = now?.ready ?? false;
  useEffect(() => {
    if (!ready || told.current) return;
    told.current = true;
    onReady();
  }, [ready, onReady]);

  if (!now || now.ready) return why ? <p role="alert" className="text-[13px] text-error">{why}</p> : null;
  const { fetching, size, done } = now;
  return (
    <section aria-label={t('ffmpeg.title')} className="flex items-center gap-3.5 rounded-xl border border-border bg-surface-primary px-4 py-3.5">
      <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-cat-audio/12 text-cat-audio"><Puzzle className="size-5" aria-hidden /></span>
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{t('ffmpeg.title')}</b>
        {fetching ? (
          <div className="mt-2 flex items-center gap-3">
            <div className="min-w-0 flex-1"><ProgressBar label={t('ffmpeg.fetching')} percent={done ? Math.floor((done / size) * 100) : null} /></div>
            <span className="shrink-0 text-caption tabular-nums text-text-secondary">{formatBytes(done)}/{formatBytes(size)}</span>
          </div>
        ) : (
          <p className="text-[13px] text-text-secondary">{t(size ? 'ffmpeg.text' : 'ffmpeg.none')}</p>
        )}
        {why && <p role="alert" className="mt-1 text-[13px] text-error">{why}</p>}
      </div>
      {fetching
        ? <IconButton icon={X} label={t('ffmpeg.stop')} onClick={stop} />
        : size > 0 && <Button variant="primary" icon={Download} onClick={() => void fetch()}>{t('ffmpeg.fetch', { size: formatBytes(size) })}</Button>}
    </section>
  );
}
