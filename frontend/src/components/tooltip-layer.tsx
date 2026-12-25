import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

const EDGE = 8;
const GAP = 7;

/**
 * The one tooltip of the app: it shows the data-tip of what is under the pointer or has keyboard focus.
 * Being a single layer on the body, it is never cut off by a scrolling panel.
 */
export function TooltipLayer() {
  const [target, setTarget] = useState<HTMLElement | null>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const find = (event: Event) => (event.target instanceof Element ? event.target.closest<HTMLElement>('[data-tip]') : null);
    const onOver = (event: Event) => setTarget(find(event));
    const onFocus = (event: Event) => {
      const found = find(event);
      // Focus set by a click, or given back after a dialog, should not pop a tooltip up.
      setTarget(found?.matches(':focus-visible') ? found : null);
    };
    const hide = () => setTarget(null);
    const onKey = (event: KeyboardEvent) => event.key === 'Escape' && hide();
    document.addEventListener('mouseover', onOver);
    document.addEventListener('focusin', onFocus);
    document.addEventListener('focusout', hide);
    document.addEventListener('click', hide);
    document.addEventListener('scroll', hide, true);
    document.addEventListener('keydown', onKey);
    document.documentElement.addEventListener('mouseleave', hide);
    return () => {
      document.removeEventListener('mouseover', onOver);
      document.removeEventListener('focusin', onFocus);
      document.removeEventListener('focusout', hide);
      document.removeEventListener('click', hide);
      document.removeEventListener('scroll', hide, true);
      document.removeEventListener('keydown', onKey);
      document.documentElement.removeEventListener('mouseleave', hide);
    };
  }, []);

  useLayoutEffect(() => {
    if (!target || !box.current) return;
    const { offsetWidth: width, offsetHeight: height, style } = box.current;
    const at = target.getBoundingClientRect();
    style.left = `${Math.max(EDGE, Math.min(innerWidth - width - EDGE, at.left + at.width / 2 - width / 2))}px`;
    style.top = `${at.bottom + height + GAP + 3 > innerHeight ? at.top - height - GAP : at.bottom + GAP}px`;
  }, [target]);

  if (!target?.isConnected) return null;
  return createPortal(
    <div
      ref={box}
      role="tooltip"
      className="pointer-events-none fixed left-0 top-0 z-[300] w-max max-w-[280px] rounded-lg [overflow-wrap:anywhere] border border-[#3a3d42] bg-[#1c1e21] px-2.5 py-1.5 text-[12.5px] leading-snug text-[#f4f5f7] shadow-[var(--shadow-2)]"
    >
      {target.dataset.tip}
    </div>,
    document.body,
  );
}
