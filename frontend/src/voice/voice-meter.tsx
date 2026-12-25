import { Mic } from 'lucide-react';
import { useEffect, useRef, useState, type RefObject } from 'react';
import { cn } from '../lib/class-names';
import { t } from '../lib/translate';
import type { Heard } from './speech-cutter';

const BARS = 96;
const EVERY = 2; // frames for one bar: 40 ms
const SILENT_AFTER = 4000;

const REST = 0.1;

const height = (strength: number) => REST + (1 - REST) * strength;

/**
 * The sound as it comes in: bars run from right to left, high and orange while somebody speaks, low and grey while it is quiet.
 * The ring around the microphone grows with the voice, and another one turns while the model loads. The first two are moved without React, 25 times a second.
 */
export function VoiceMeter({ meter, loading }: { meter: RefObject<((heard: Heard) => void) | null>; loading: boolean }) {
  const strip = useRef<HTMLDivElement>(null);
  const halo = useRef<HTMLSpanElement>(null);
  // Before the first word the person is told that they can speak now.
  const [hint, setHint] = useState<'speak' | 'silent' | null>('speak');
  const [seconds, setSeconds] = useState(0);

  useEffect(() => {
    const bars = [...(strip.current?.children ?? [])].filter((bar) => bar instanceof HTMLElement);
    const history = bars.map(() => ({ strength: 0, voice: false }));
    const began = Date.now();
    let lastVoice = 0;
    let frames = 0;
    let top: Heard = { strength: 0, voice: false };
    meter.current = (heard) => {
      top = { strength: Math.max(top.strength, heard.strength), voice: top.voice || heard.voice };
      if (heard.voice) lastVoice = Date.now();
      if (++frames % EVERY) return;
      history.shift();
      history.push(top);
      if (halo.current) {
        halo.current.style.transform = `scale(${top.voice ? 0.75 + height(top.strength) * 0.6 : 0.6})`;
        halo.current.style.opacity = top.voice ? '1' : '0';
      }
      top = { strength: 0, voice: false };
      bars.forEach((bar, i) => {
        const { strength, voice } = history[i] ?? top;
        bar.style.transform = `scaleY(${height(strength)})`;
        bar.toggleAttribute('data-voice', voice);
      });
      setHint(Date.now() - (lastVoice || began) > SILENT_AFTER ? 'silent' : lastVoice ? null : 'speak');
      setSeconds(Math.floor((Date.now() - began) / 1000));
    };
    return () => {
      meter.current = null;
    };
  }, [meter]);

  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <span className="relative grid size-9 shrink-0 place-items-center text-accent" {...(loading ? { role: 'img', 'aria-label': t('voice.loading'), 'data-tip': t('voice.loading_tip') } : { 'aria-hidden': true })}>
        <span ref={halo} className="absolute inset-1 rounded-full bg-accent/25 opacity-0 transition-[transform,opacity] duration-100" />
        {loading && <span className="absolute inset-0.5 animate-spin rounded-full border-2 border-accent/20 border-t-accent" />}
        <Mic className="relative size-4" aria-hidden />
      </span>
      <div className="relative h-9 min-w-0 flex-1 overflow-hidden">
        <div ref={strip} aria-hidden className={cn('flex h-full items-center justify-end gap-[3px] transition-opacity duration-300 [mask-image:linear-gradient(to_right,transparent,black_35%)]', hint && 'opacity-25')}>
          {Array.from({ length: BARS }, (_, i) => (
            <i key={i} style={{ transform: `scaleY(${REST})` }} className="h-8 w-[3px] shrink-0 rounded-full bg-text-muted/70 transition-[transform,background-color] duration-75 data-voice:bg-accent" />
          ))}
        </div>
        <span role="status" className="absolute inset-0 grid place-items-center text-[12.5px] text-text-secondary">
          <span className={cn('truncate transition-opacity duration-300', !hint && 'opacity-0')}>{hint && t(`voice.${hint}`)}</span>
        </span>
      </div>
      <span data-small className="shrink-0 text-[11.5px] tabular-nums text-text-secondary">{Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')}</span>
    </div>
  );
}
