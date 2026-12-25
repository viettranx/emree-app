import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';

const NEAR = 64;
/** Longer than the opening of a folded part takes. */
const UNFOLD_MS = 400;

/**
 * Keeps a scrolling box at its end while the content grows, until the person scrolls up.
 * Going up always wins, even by a little: otherwise the next piece of text would pull them back.
 */
export function useStickToBottom() {
  const box = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const sticks = useRef(true);
  const lastTop = useRef(0);
  const [away, setAway] = useState(false);

  const follow = useCallback(() => {
    if (sticks.current && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, []);

  useLayoutEffect(follow, [follow]);
  useEffect(() => {
    const [outer, inner] = [box.current, content.current];
    if (!outer || !inner) return;
    const toGo = () => outer.scrollHeight - outer.scrollTop - outer.clientHeight;
    const onScroll = () => {
      const left = toGo();
      if (left < 2 || (left < NEAR && outer.scrollTop > lastTop.current)) sticks.current = true;
      else if (outer.scrollTop < lastTop.current) sticks.current = false;
      lastTop.current = outer.scrollTop;
      setAway(!sticks.current);
    };
    // Unfolding something must not move it away from under the pointer.
    let unfolding: ReturnType<typeof setTimeout> | undefined;
    const onClick = (event: MouseEvent) => {
      if (!(event.target instanceof Element && event.target.closest('summary'))) return;
      sticks.current = false;
      clearTimeout(unfolding);
      unfolding = setTimeout(() => {
        sticks.current = toGo() < 2;
        setAway(!sticks.current);
      }, UNFOLD_MS);
    };
    outer.addEventListener('scroll', onScroll, { passive: true });
    outer.addEventListener('click', onClick);
    // The box itself changes too, when the message field below it grows.
    const sizes = new ResizeObserver(follow);
    sizes.observe(outer);
    sizes.observe(inner);
    return () => {
      clearTimeout(unfolding);
      outer.removeEventListener('scroll', onScroll);
      outer.removeEventListener('click', onClick);
      sizes.disconnect();
    };
  }, [follow]);

  const toBottom = useCallback((smooth: boolean) => {
    sticks.current = !smooth; // a smooth ride ends at the bottom, which makes it stick again
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    box.current?.scrollTo({ top: box.current.scrollHeight, behavior: smooth && !calm ? 'smooth' : 'instant' });
  }, []);

  return { box, content, away, toBottom };
}
