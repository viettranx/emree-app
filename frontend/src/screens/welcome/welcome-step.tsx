import { AudioLines, Bot, ChartColumn, FileText, ImagePlay, LibraryBig, NotebookPen, PencilLine, ScanText, Shirt, SpellCheck, Volume2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { FashionService, SpeakService } from '../../api/localai/internal/api';
import { Pill } from '../../components/pill';
import { cn, FOCUS } from '../../lib/class-names';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import { useMediaQuery } from '../../lib/use-media-query';
import { needsNvidia } from '../start/jobs';
import { StepHead } from './step-head';

const AUDIO = 'bg-cat-audio/12 text-cat-audio';
const DOC = 'bg-cat-doc/12 text-cat-doc';
const IMAGE = 'bg-cat-image/12 text-cat-image';
const FASHION = 'bg-cat-fashion/12 text-cat-fashion';

/** What the app is for, six at a time. soon: this version cannot do it yet, and nobody should find that out only after a large download. */
const PAGES = [
  [
    { id: 'meeting', icon: NotebookPen, look: AUDIO, soon: false },
    { id: 'write', icon: PencilLine, look: DOC, soon: false },
    { id: 'media', icon: ImagePlay, look: IMAGE, soon: true },
    { id: 'document', icon: FileText, look: DOC, soon: false },
    { id: 'report', icon: ChartColumn, look: DOC, soon: false },
    { id: 'knowledge', icon: LibraryBig, look: AUDIO, soon: false },
  ],
  [
    { id: 'transcribe', icon: AudioLines, look: AUDIO, soon: false },
    { id: 'fashion', icon: Shirt, look: FASHION, soon: true },
    { id: 'voice', icon: Volume2, look: AUDIO, soon: true },
    { id: 'scan', icon: ScanText, look: DOC, soon: false },
    { id: 'proofread', icon: SpellCheck, look: DOC, soon: false },
    { id: 'bots', icon: Bot, look: IMAGE, soon: false },
  ],
] as const;

const STAY = 4000;

export function WelcomeStep({ os }: { os: string }) {
  return (
    <>
      <StepHead title={t('welcome.title')} text={t('welcome.text')} />
      <Jobs os={os} />
    </>
  );
}

/** Pictures, outfits and voices are only planned where there is no engine for them. */
const findEngines = async () => {
  const [fashion, speak] = await Promise.all([unwrap(FashionService.View(), null), unwrap(SpeakService.View(), null)]);
  return { media: !!fashion?.pack.id, fashion: !!fashion?.pack.id, voice: !!speak?.pack };
};

function Jobs({ os }: { os: string }) {
  // On some Linux computers the web view copies the whole window for every frame, about 80 ms each: there the page comes in with one short fade.
  const cardByCard = os !== 'linux';
  const { state } = useCall(findEngines);
  const here: Record<string, boolean> = state.status === 'ready' ? state.data : {};
  const [page, setPage] = useState(0);
  const [held, setHeld] = useState(false);
  const still = useMediaQuery('(prefers-reduced-motion: reduce)');
  // Set anew after every change, so a page chosen by hand stays as long as the others.
  useEffect(() => {
    if (held || still) return;
    const timer = setTimeout(() => setPage((page + 1) % PAGES.length), STAY);
    return () => clearTimeout(timer);
  }, [page, held, still]);
  return (
    // It waits only for the keyboard: the mouse nearly always rests on the cards, and a click on a dot must not stop it for good.
    <div onFocus={(event) => setHeld(event.target.matches(':focus-visible'))} onBlur={() => setHeld(false)}>
      {/* All pages lie in the same place, so the height never changes. */}
      <div className="grid">
        {PAGES.map((jobs, at) => (
          <ul key={at} inert={at !== page} className={cn('col-start-1 row-start-1 grid grid-cols-3 gap-3', !cardByCard && (at === page ? 'transition-opacity duration-200 ease-out motion-reduce:transition-none' : 'opacity-0'))}>
            {jobs.map(({ id, icon: Icon, look, soon }, i) => (
              <li
                key={id}
                className={cn(
                  'flex min-w-0 flex-col rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] dark:bg-surface-secondary',
                  cardByCard && 'transition-[opacity,translate] ease-out motion-reduce:transition-none',
                  cardByCard && (at === page ? 'duration-500' : cn('opacity-0 duration-300', at < page ? '-translate-x-10' : 'translate-x-10')),
                )}
                // One card after the other changes in its place, so the page is never empty in between.
                style={cardByCard ? { transitionDelay: at === page ? `${100 + i * 70}ms` : `${i * 70}ms` } : undefined}
              >
                <span className="mb-3 flex items-start justify-between gap-2">
                  <span className={cn('grid size-11 place-items-center rounded-xl', look)}><Icon className="size-5" aria-hidden /></span>
                  {soon && !here[id] && <Pill>{t(needsNvidia(os, id) ? 'job.on_nvidia' : 'welcome.soon')}</Pill>}
                </span>
                <b className="text-[15.5px] font-semibold leading-snug">{t(`welcome.job_${id}`)}</b>
                <span className="mt-1 text-[13px] leading-5 text-text-secondary">{t(`welcome.job_${id}_text`)}</span>
              </li>
            ))}
          </ul>
        ))}
      </div>
      <div className="mt-3 flex justify-center gap-1">
        {PAGES.map((_, at) => (
          <button key={at} type="button" onClick={() => setPage(at)} aria-label={t('welcome.jobs_page', { n: String(at + 1), all: String(PAGES.length) })} aria-current={at === page || undefined} className={cn('grid h-6 cursor-pointer place-items-center rounded-full px-1.5', FOCUS)}>
            <span className={cn('h-1.5 rounded-full transition-[width,background-color] duration-300', at === page ? 'w-5 bg-text-secondary' : 'w-1.5 bg-text-muted/40')} />
          </button>
        ))}
      </div>
    </div>
  );
}
