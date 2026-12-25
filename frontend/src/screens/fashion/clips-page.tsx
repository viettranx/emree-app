import { CircleAlert, CircleCheck, Film, Play, RefreshCw, Trash2 } from 'lucide-react';
import { useRef, useState } from 'react';
import type { Clip, Parts } from '../../api/localai/internal/fashion';
import { Card } from '../../components/card';
import { Checkbox } from '../../components/checkbox';
import { useConfirm } from '../../components/confirm-dialog';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashion, useFashionStore } from './fashion-context';
import { isWaiting, looksOf } from './fashion-store';
import { LivePicture, Stages } from './live-picture';
import { whyOf } from './making-page';
import { AIMark, Frame, Picture } from './picture';

/** All clips. live adds how far the one in work is. */
export function ClipsPage({ clips, live = false }: { clips: Clip[]; live?: boolean }) {
  const now = useFashion((state) => state.now);
  const failed = clips.find(({ state }) => state === 'failed');
  const working = clips.some(isWaiting);
  const made = clips.filter(({ state }) => state === 'done').length;
  const total = String(clips.length);
  const phase = !now.id ? 'between' : now.stage === 'load' ? 'loading' : 'making';
  return (
    <div className="flex min-w-0 flex-col gap-4">
      {failed && !working && <Note tone="err" icon={CircleAlert} title={t('fashion.film_failed', { name: failed.name })}>{whyOf(failed.code)}</Note>}
      {live && (working || !failed) && (
        <Card>
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-2.5" role="status">
              {!working && <CircleCheck className="size-4 shrink-0 text-success" aria-hidden />}
              <b className="min-w-0 flex-1 font-semibold">{working ? t(`fashion.film_${phase}`, { n: String(made + 1), total }) : t('fashion.film_made', { n: String(made), total })}</b>
              {working && <span className="text-[13px] text-text-secondary">{t(`fashion.film_${phase}_hint`)}</span>}
            </div>
            {working && now.id && <Stages now={now} work="film" />}
          </div>
        </Card>
      )}
      <div className={cn('grid w-full gap-4', live ? 'mx-auto max-w-[820px] grid-cols-3' : 'grid-cols-2')}>
        {clips.map((clip) => <ClipTile key={clip.id} clip={clip} />)}
      </div>
    </div>
  );
}

function ClipTile({ clip }: { clip: Clip }) {
  const store = useFashionStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const waiting = isWaiting(clip);
  const remove = async () => {
    const yes = clip.state === 'failed' || (await confirm({ title: t('fashion.remove_clip_title'), text: t('fashion.remove_clip_text'), confirmLabel: t('fashion.remove_yes'), danger: true }));
    if (yes) await run(() => store.removeClip(clip.id));
  };
  return (
    <div className="min-w-0">
      <Frame>{waiting ? <LivePicture id={clip.id} work="film" /> : clip.state === 'done' ? <Player clip={clip} /> : <Still clip={clip} />}</Frame>
      <div className="mt-1.5 flex min-h-8 items-center gap-1">
        <b className="min-w-0 flex-1 truncate text-[13px] font-medium" title={clip.name}>{clip.name}</b>
        {!waiting && !clip.old && <IconButton icon={RefreshCw} size="sm" label={t('fashion.film_again')} disabled={busy} onClick={() => void run(() => store.filmAgain(clip.id))} />}
        {!waiting && <IconButton icon={Trash2} size="sm" label={t('fashion.remove_clip')} disabled={busy} onClick={() => void remove()} />}
      </div>
      {clip.old && !waiting && <p className="text-caption text-text-muted">{t('fashion.clip_old')}</p>}
    </div>
  );
}

/** The approved picture, which is the first frame of the clip. */
function Still({ clip }: { clip: Clip }) {
  const look = useFashion(looksOf).find(({ id }) => id === clip.look);
  if (clip.old || !look) return <span className="absolute inset-0 grid place-items-center text-text-muted">{clip.state !== 'done' && <Film className="size-6" aria-hidden />}</span>;
  return <Picture kind="picture" id={look.id} version={look.picture} alt={t('fashion.worn', { name: clip.name })} className={clip.state === 'failed' ? 'opacity-40' : ''} />;
}

/** A clip is fetched when it is played for the first time. */
function Player({ clip }: { clip: Clip }) {
  const store = useFashionStore();
  const { busy, run } = useAction();
  const video = useRef<HTMLVideoElement>(null);
  const [url, setUrl] = useState('');
  const [playing, setPlaying] = useState(false);
  const [broken, setBroken] = useState(false);
  const press = () => {
    if (!url) return void run(async () => setUrl(await store.clip(clip.id)));
    if (video.current?.paused) void video.current.play().catch(() => setBroken(true));
    else video.current?.pause();
  };
  if (broken) return <span role="alert" className="absolute inset-0 grid place-items-center p-3 text-center text-[13px] text-text-secondary">{t('fashion.clip_unplayable')}</span>;
  return (
    <>
      {url
        ? <video ref={video} src={url} muted loop playsInline autoPlay onPlay={() => setPlaying(true)} onPause={() => setPlaying(false)} onError={() => setBroken(true)} className="absolute inset-0 size-full object-cover" />
        : <><Still clip={clip} /><AIMark /></>}
      <button type="button" disabled={busy} aria-label={t(playing ? 'fashion.pause' : 'fashion.play', { name: clip.name })} onClick={press} className={cn('absolute inset-0 grid cursor-pointer place-items-center rounded-xl', FOCUS)}>
        {!playing && <span className="grid size-12 place-items-center rounded-full bg-black/60 text-white"><Play className="size-5" aria-hidden /></span>}
      </button>
    </>
  );
}

type SaveProps = { pictures: number; clips: number; parts: Parts; onChange: (parts: Parts) => void };

export function SaveCard({ pictures, clips, parts, onChange }: SaveProps) {
  return (
    <Card title={t('fashion.save_title')}>
      {pictures > 0 && <Checkbox label={t('fashion.save_pictures', { n: String(pictures) })} checked={parts.pictures} onChange={(on) => onChange({ ...parts, pictures: on })} />}
      {clips > 0 && <Checkbox label={t('fashion.save_clips', { n: String(clips) })} checked={parts.clips} onChange={(on) => onChange({ ...parts, clips: on })} />}
      {clips > 1 && (
        <Checkbox
          label={<>{t('fashion.save_joined', { n: String(clips) })}<span className="block text-caption text-text-muted">{t('fashion.save_joined_text')}</span></>}
          checked={parts.joined}
          onChange={(on) => onChange({ ...parts, joined: on })}
        />
      )}
      <p className="mt-2.5 border-t border-border pt-2.5 text-caption text-text-muted">{t('fashion.save_mark')}</p>
    </Card>
  );
}
