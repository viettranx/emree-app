import { useEffect, useLayoutEffect, type RefObject } from 'react';

const EDGE = 8;

/** Puts a box under the button that opened it, or above when there is no room, always inside the window. It closes when the person goes on elsewhere. */
export function usePopup(box: RefObject<HTMLElement | null>, trigger: RefObject<HTMLElement | null>, onClose: (returnFocus: boolean) => void) {
  useLayoutEffect(() => {
    if (!box.current || !trigger.current) return;
    const at = trigger.current.getBoundingClientRect();
    box.current.style.minWidth = `${at.width}px`;
    const { offsetWidth: width, offsetHeight: height, style } = box.current;
    style.left = `${Math.max(EDGE, Math.min(at.left, innerWidth - width - EDGE))}px`;
    const below = at.bottom + 4 + height <= innerHeight - EDGE;
    if (!below && at.top - height - 4 >= EDGE) {
      // Held at its lower edge, so it stays on its button when its content changes.
      style.top = 'auto';
      style.bottom = `${innerHeight - at.top + 4}px`;
    } else style.top = `${below ? at.bottom + 4 : EDGE}px`;
  }, [box, trigger]);

  useEffect(() => {
    const outside = (event: Event) => {
      if (!(event.target instanceof Node) || box.current?.contains(event.target) || trigger.current?.contains(event.target)) return;
      onClose(false);
    };
    const moved = (event: Event) => {
      if (event.target instanceof Node && box.current?.contains(event.target)) return; // the list itself scrolls
      onClose(false);
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('scroll', moved, true);
    window.addEventListener('resize', moved);
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('scroll', moved, true);
      window.removeEventListener('resize', moved);
    };
  }, [box, trigger, onClose]);
}

/** Presses inside a frame never reach the page around it, so whoever listens in the frame tells of them here. */
export const pressedElsewhere = () => document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
