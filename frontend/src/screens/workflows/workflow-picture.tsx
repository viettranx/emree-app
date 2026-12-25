import { ArrowRight, Clapperboard, Image, Play, Shirt, UserRound } from 'lucide-react';
import type { ReactNode } from 'react';
import type { Info } from '../../api/localai/internal/flow';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import en from '../../i18n/workflow-pictures.en.json';
import vi from '../../i18n/workflow-pictures.vi.json';
import { inLanguage } from '../../lib/language';

type Tone = 'audio' | 'doc' | 'table' | 'write' | 'image' | 'clip';
type Thing =
  | { kind: 'sound'; text: string }
  | { kind: 'files'; files: [string, string][] }
  | { kind: 'page' | 'todo'; title?: string; lines: string[] }
  | { kind: 'tags' | 'video'; lines: string[] }
  | { kind: 'change'; title: string; from: string; to: string; more: string }
  | { kind: 'table'; rows: string[][]; mark?: number }
  | { kind: 'photos'; photos: ('outfit' | 'person' | 'picture' | 'clip')[] }
  | { kind: 'bars'; title: string; bars: [string, number][] };
type Picture = { tone: Tone; takes: string; gives: string; left: Thing; right: Thing };

const KNOWN = inLanguage(vi, en as unknown as typeof vi) as unknown as Record<string, Picture>;
const TONES: Record<Tone, { ground: string; ink: string }> = {
  audio: { ground: 'bg-cat-audio/10', ink: 'text-cat-audio' },
  doc: { ground: 'bg-cat-doc/10', ink: 'text-cat-doc' },
  table: { ground: 'bg-success/10', ink: 'text-success-text' },
  image: { ground: 'bg-cat-image/10', ink: 'text-cat-image' },
  clip: { ground: 'bg-cat-fashion/10', ink: 'text-cat-fashion' },
  write: { ground: 'bg-cat-image/10', ink: 'text-cat-image' },
};
const PHOTOS = { outfit: Shirt, person: UserRound, picture: Image, clip: Clapperboard };
const FILES: Record<string, string> = { DOCX: 'bg-[#2b579a]', PDF: 'bg-[#b3261e]', XLSX: 'bg-[#1d6f42]', JPG: 'bg-[#6b4fa0]', HTML: 'bg-[#c2410c]' };
const SHEET = 'w-full rounded-lg border border-border bg-surface-primary shadow-[var(--shadow-1)] dark:bg-surface-tertiary';
const SOUND = [5, 11, 20, 30, 16, 24, 34, 18, 9, 22, 31, 14, 26, 12, 19, 8];

/** A workflow made from one of the app looks like it. */
const pictureOf = ({ id, base }: Info): Picture | undefined => KNOWN[id] ?? KNOWN[base];
export const inkOf = (info: Info) => TONES[pictureOf(info)?.tone ?? 'doc'].ink;

/** What goes in and what comes out, as a small example. */
export function WorkflowPicture({ info }: { info: Info }) {
  const picture = pictureOf(info);
  const { ground, ink } = TONES[picture?.tone ?? 'doc'];
  const some = (names: string[] | null, none: string): Thing => ({ kind: 'tags', lines: names?.length ? names.slice(0, 3) : [none] });
  const { takes, gives } = info;
  return (
    <div data-small className={cn('grid min-h-[200px] grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] gap-3 p-4', ground)}>
      <Side label={t('flow.takes')} what={picture?.takes}><Sample thing={picture?.left ?? some(takes, t('flow.takes_none'))} ink={ink} /></Side>
      <span className={cn('grid size-8 place-items-center self-center rounded-full border border-border bg-surface-primary dark:bg-surface-tertiary', ink)}><ArrowRight className="size-4" aria-hidden /></span>
      <Side label={t('flow.gives')} what={picture?.gives}><Sample thing={picture?.right ?? some(gives, t('flow.gives_none'))} ink={ink} /></Side>
    </div>
  );
}

function Side({ label, what, children }: { label: string; what?: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <p className="text-[12px] leading-4 text-text-secondary">{label}{what && <b className="block text-[13px] font-semibold leading-[18px] text-text-primary">{what}</b>}</p>
      <div className="flex flex-1 items-center" aria-hidden={what ? true : undefined}>{children}</div>
    </div>
  );
}

function Sample({ thing, ink }: { thing: Thing; ink: string }) {
  switch (thing.kind) {
    case 'sound':
      return (
        <div className={cn(SHEET, 'p-2.5')}>
          <div className={cn('flex h-9 items-center gap-[3px] overflow-hidden', ink)}>{SOUND.map((height, i) => <i key={i} className="w-[3px] shrink-0 rounded-full bg-current" style={{ height }} />)}</div>
          <Line>{thing.text}</Line>
        </div>
      );
    case 'files':
      return (
        <div className="flex w-full flex-col gap-1.5">
          {thing.files.map(([kind, name]) => (
            <span key={name} className={cn(SHEET, 'flex items-center gap-1.5 px-2 py-1.5 text-[12px] leading-4')}>
              <span className={cn('rounded px-1 text-[11px] font-bold text-white', FILES[kind])}>{kind}</span><span className="truncate">{name}</span>
            </span>
          ))}
        </div>
      );
    case 'page':
      return <div className={cn(SHEET, 'p-2.5')}>{thing.title && <Title>{thing.title}</Title>}{thing.lines.map((line) => <Line key={line}>{line}</Line>)}</div>;
    case 'todo':
      return (
        <div className={cn(SHEET, 'p-2.5')}>
          <Title>{thing.title}</Title>
          {thing.lines.map((line) => <span key={line} className="flex items-center gap-1.5"><span className="size-3.5 shrink-0 rounded border border-border" /><Line>{line}</Line></span>)}
        </div>
      );
    case 'tags':
      return <div className="flex w-full flex-col gap-1.5">{thing.lines.map((line, i) => <span key={i} title={line} className={cn(SHEET, 'truncate px-2.5 py-1.5 text-[12px] font-medium leading-4')}>{line}</span>)}</div>;
    case 'change':
      return (
        <div className={cn(SHEET, 'p-2.5 text-[12px] leading-[19px]')}>
          <Title>{thing.title}</Title>
          <span className="block text-error line-through">{thing.from}</span><span className="block text-success-text">{thing.to}</span><Line>{thing.more}</Line>
        </div>
      );
    case 'table':
      return (
        <div className={cn(SHEET, 'overflow-hidden text-[12px] leading-4')}>
          {thing.rows.map((row, i) => (
            <div key={i} className={cn('grid grid-cols-2', i === 0 ? 'bg-success/15 font-semibold' : 'border-t border-border text-text-secondary', i === thing.mark && 'bg-warning/15')}>
              {row.map((cell) => <span key={cell} className="truncate px-2 py-1">{cell}</span>)}
            </div>
          ))}
        </div>
      );
    case 'bars':
      return (
        <div className={cn(SHEET, 'p-2.5')}>
          <Title>{thing.title}</Title>
          {thing.bars.map(([name, share]) => <span key={name} className="flex items-center gap-1.5"><span className="w-8 shrink-0"><Line>{name}</Line></span><span className="flex-1"><i className="block h-2 rounded bg-success" style={{ width: `${share}%` }} /></span></span>)}
        </div>
      );
    case 'photos':
      return (
        <div className="flex w-full gap-1.5">
          {thing.photos.map((photo, i) => {
            const Icon = PHOTOS[photo];
            return <span key={i} className={cn(SHEET, 'grid h-20 min-w-0 flex-1 place-items-center', ink)}><Icon className="size-6" strokeWidth={1.6} /></span>;
          })}
        </div>
      );
    case 'video':
      return (
        <div className="flex h-24 w-full flex-col items-center justify-end rounded-lg bg-[#24282d] p-2 text-[12px] leading-[17px] text-white">
          {thing.lines.length === 0 && <Play className="m-auto size-6" />}
          {thing.lines.map((line) => <span key={line} className="max-w-full truncate rounded bg-black/60 px-1.5">{line}</span>)}
        </div>
      );
  }
}

const Title = ({ children }: { children: ReactNode }) => <b className="mb-1 block truncate text-[12px] font-semibold leading-4">{children}</b>;
const Line = ({ children }: { children: ReactNode }) => <span className="block truncate text-[12px] leading-[19px] text-text-secondary">{children}</span>;
