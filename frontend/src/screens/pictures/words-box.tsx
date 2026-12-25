import { RotateCw } from 'lucide-react';
import type { KeyboardEvent, PointerEvent } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { LARGEST, SMALLEST, type Box, type Words } from './put-words';

type Grip = 'move' | 'size' | 'width' | 'turn';
const within = (value: number, least: number, most: number) => Math.min(Math.max(value, least), most);
const near = (value: number, marks: number[], reach: number) => marks.find((mark) => Math.abs(value - mark) < reach) ?? value;
const straight = (degrees: number) => ((((degrees + 180) % 360) + 360) % 360) - 180;

/** What a grip makes of the words when the pointer goes from one place to another. Places are in pixels from the corner of a picture of this size. */
export function moved(grip: Grip, words: Words, box: Box, from: { x: number; y: number }, to: { x: number; y: number }, picture: { width: number; height: number }): Partial<Words> {
  const { width, height } = picture;
  if (grip === 'move')
    return { x: near(within(words.x + (to.x - from.x) / width, 0, 1), [0.5], 0.015), y: near(within(words.y + (to.y - from.y) / height, 0, 1), [0.5], 0.015) };
  const middle = { x: words.x * width, y: words.y * height };
  if (grip === 'turn') {
    const angle = (Math.atan2(to.y - middle.y, to.x - middle.x) * 180) / Math.PI + 90; // the grip stands above the box
    return { turn: Math.round(straight(near(straight(angle), [-180, -90, 0, 90, 180], 4))) };
  }
  if (grip === 'width') {
    const angle = (words.turn * Math.PI) / 180;
    const along = Math.abs((to.x - middle.x) * Math.cos(angle) + (to.y - middle.y) * Math.sin(angle));
    return { wide: within((2 * along) / width, 0.1, 1) };
  }
  const far = (at: { x: number; y: number }) => Math.max(1, Math.hypot(at.x - middle.x, at.y - middle.y));
  const size = within((words.size * far(to)) / far(from), SMALLEST, LARGEST);
  return { size, wide: within(((box.wide * size) / words.size) * 1.01, 0.1, 1) }; // the lines stay as they are
}

const GRIP = 'absolute touch-none border-2 border-accent bg-white shadow-sm';
const ARROWS: Record<string, [number, number]> = { ArrowLeft: [-0.01, 0], ArrowRight: [0.01, 0], ArrowUp: [0, -0.01], ArrowDown: [0, 0.01] };

/** The frame around the words, to move, resize and turn them on the picture. The page has sliders for the same, so only moving needs the keyboard here. */
export function WordsBox({ words, box, onChange }: { words: Words; box: Box; onChange: (change: Partial<Words>) => void }) {
  const grab = (grip: Grip) => (event: PointerEvent<HTMLElement>) => {
    if (event.button !== 0) return;
    event.stopPropagation();
    const held = event.currentTarget;
    const picture = held.closest('[data-picture]')?.getBoundingClientRect();
    if (!picture) return;
    const at = (one: { clientX: number; clientY: number }) => ({ x: one.clientX - picture.left, y: one.clientY - picture.top });
    const from = at(event);
    held.setPointerCapture(event.pointerId);
    held.onpointermove = (next) => onChange(moved(grip, words, box, from, at(next), picture));
    held.onpointerup = held.onpointercancel = () => void (held.onpointermove = held.onpointerup = held.onpointercancel = null);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    const step = ARROWS[event.key];
    if (!step) return;
    event.preventDefault();
    onChange({ x: within(words.x + step[0], 0, 1), y: within(words.y + step[1], 0, 1) });
  };
  return (
    <div
      role="group"
      tabIndex={0}
      aria-label={t('picture.words_box')}
      onPointerDown={grab('move')}
      onKeyDown={onKeyDown}
      className={cn('absolute cursor-move touch-none rounded-sm outline-dashed outline-2 outline-accent', FOCUS)}
      style={{ left: `${words.x * 100}%`, top: `${words.y * 100}%`, width: `${box.wide * 100}%`, height: `${box.high * 100}%`, transform: `translate(-50%, -50%) rotate(${words.turn}deg)` }}
    >
      {(['-left-2 -top-2 cursor-nwse-resize', '-right-2 -top-2 cursor-nesw-resize', '-bottom-2 -left-2 cursor-nesw-resize', '-bottom-2 -right-2 cursor-nwse-resize'] as const).map((place) => <span key={place} data-grip="size" onPointerDown={grab('size')} className={cn(GRIP, 'size-4 rounded-full', place)} />)}
      {(['-left-1.5', '-right-1.5'] as const).map((place) => <span key={place} data-grip="width" onPointerDown={grab('width')} className={cn(GRIP, 'top-1/2 h-6 w-3 -translate-y-1/2 cursor-ew-resize rounded-full', place)} />)}
      <span data-grip="turn" onPointerDown={grab('turn')} className={cn(GRIP, 'left-1/2 grid size-6 -translate-x-1/2 cursor-grab place-items-center rounded-full text-accent', words.y < 0.15 && Math.abs(words.turn) < 90 ? '-bottom-8' : '-top-8')}><RotateCw className="size-3.5" aria-hidden /></span>
    </div>
  );
}
