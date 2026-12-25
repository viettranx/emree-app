import { Play } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { FileRef } from '../../api/localai/internal/flow';
import { unwrap } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { AIMark, ClosePicture, Fetched, Frame } from '../fashion/picture';

const readClip = ({ id, name, size }: FileRef) => unwrap(WorkflowService.Clip({ id, name, size }), '');

/** A picture or a clip of a run, large enough to judge it. */
export function PictureTile({ file, clip = false }: { file: FileRef; clip?: boolean }) {
  return clip ? <Frame><Player key={file.id} file={file} /></Frame> : <Still key={file.id} file={file} />;
}

/** The frame takes the shape of the picture as soon as that is known. */
function Still({ file: { id, name, size, mark } }: { file: FileRef }) {
  const [ratio, setRatio] = useState(mark ? undefined : 1);
  const read = useCallback(async () => {
    const url = await unwrap(WorkflowService.Picture({ id, name, size }), '');
    if (url) {
      const image = new Image();
      image.onload = () => setRatio(Math.min(2, Math.max(0.6, image.naturalWidth / image.naturalHeight)));
      image.src = url;
    }
    return url;
  }, [id, name, size]);
  return <Frame ratio={ratio}><ClosePicture label={name} mark={mark && <AIMark />}><Fetched read={read} alt={name} /></ClosePicture></Frame>;
}

/** Shows the first moment of the clip until it is played. */
function Player({ file }: { file: FileRef }) {
  const video = useRef<HTMLVideoElement>(null);
  const [playing, setPlaying] = useState(false);
  const { url, broken, fail } = useClip(file);
  if (broken) return <span role="alert" className="absolute inset-0 grid place-items-center p-3 text-center text-[13px] text-text-secondary">{t('fashion.clip_unplayable')}</span>;
  const press = () => {
    if (video.current?.paused) void video.current.play().catch(fail);
    else video.current?.pause();
  };
  return (
    <>
      {url && <video ref={video} src={url} muted loop playsInline preload="auto" onPlay={() => setPlaying(true)} onPause={() => setPlaying(false)} onError={fail} className="absolute inset-0 size-full object-cover" />}
      <button type="button" disabled={!url} aria-label={t(playing ? 'fashion.pause' : 'fashion.play', { name: file.name })} onClick={press} className={cn('absolute inset-0 grid cursor-pointer place-items-center rounded-xl', FOCUS)}>
        {!playing && <span className="grid size-12 place-items-center rounded-full bg-black/60 text-white"><Play className="size-5" aria-hidden /></span>}
      </button>
    </>
  );
}

function useClip({ id, name, size }: FileRef) {
  const [url, setUrl] = useState('');
  const [broken, setBroken] = useState(false);
  const fail = useCallback(() => setBroken(true), []);
  useEffect(() => {
    let here = true;
    readClip({ id, name, size }).then((next) => here && (next ? setUrl(next) : fail()), () => here && fail());
    return () => void (here = false);
  }, [id, name, size, fail]);
  return { url, broken, fail };
}

/** A clip as small as a photo beside it. */
export function ClipThumb({ file }: { file: FileRef }) {
  const { url, broken, fail } = useClip(file);
  return url && !broken ? <video src={url} muted playsInline preload="auto" onError={fail} aria-hidden className="size-full object-cover" /> : <Play className="size-4 text-text-muted" aria-hidden />;
}
