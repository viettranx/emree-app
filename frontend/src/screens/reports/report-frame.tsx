import { useEffectEvent, useRef, useState, useEffect } from 'react';
import { pressedElsewhere } from '../../components/use-popup';
import { t } from '../../lib/translate';

type Props = {
  html: string;
  title: string;
  /** A value was pressed that can be looked at alone. */
  onOnly?: (role: string, value: string) => void;
  /** A part of the report was pressed, in the editor. */
  onBlock?: (id: string) => void;
  /** The part that is being changed. */
  chosen?: string;
};

/**
 * A page made by Go, in a frame that never runs a script: the sandbox forbids it, whatever the page holds.
 * What is pressed in it is listened to from here, and the place where the person reads stays when the page is made again.
 */
export function ReportFrame({ html, title, onOnly, onBlock, chosen }: Props) {
  const frame = useRef<HTMLIFrameElement>(null);
  const top = useRef(0);
  const [loads, setLoads] = useState(0);
  const pick = (at: Element) => {
    const [role = '', ...value] = (at.closest<HTMLElement>('[data-only]')?.dataset.only ?? '').split(':');
    const block = at.closest<HTMLElement>('[data-b]')?.dataset.b;
    if (role && onOnly) onOnly(role, value.join(':'));
    else if (block && !at.closest('summary')) onBlock?.(block);
  };
  const press = useEffectEvent((event: Event) => {
    const { target } = event;
    // Elements of a frame belong to another window, so instanceof says no to them.
    const at = target && 'closest' in target ? (target as Element) : null;
    if (!at) return;
    if (at.closest('a')) event.preventDefault(); // nothing in a page may lead away from it
    pick(at);
  });

  const loaded = () => {
    const page = frame.current?.contentDocument;
    if (!page) return;
    page.addEventListener('pointerdown', pressedElsewhere);
    page.addEventListener('click', (event) => press(event));
    page.addEventListener('scroll', () => (top.current = page.scrollingElement?.scrollTop ?? 0));
    page.addEventListener('keydown', (event) => {
      const at = page.activeElement;
      if (event.key === 'Enter' && at?.matches('[data-only]')) press(event);
    });
    for (const link of page.querySelectorAll<HTMLElement>('[data-only]')) {
      const value = link.dataset.only?.split(':').slice(1).join(':') ?? '';
      link.tabIndex = 0;
      link.setAttribute('role', 'button');
      link.title = t('report.only_tip', { name: value });
    }
    page.scrollingElement?.scrollTo({ top: top.current, behavior: 'instant' });
    setLoads((n) => n + 1);
  };

  // Styles set through the element are not what the policy of the page forbids.
  useEffect(() => {
    const page = frame.current?.contentDocument;
    if (!page || !onBlock) return;
    for (const part of page.querySelectorAll<HTMLElement>('[data-b]')) {
      const on = part.dataset.b === chosen;
      part.style.cursor = 'pointer';
      part.style.outline = on ? `2px solid ${getComputedStyle(document.documentElement).getPropertyValue('--color-accent')}` : '';
      part.style.outlineOffset = on ? '4px' : '';
    }
  }, [chosen, loads, onBlock]);
  useEffect(() => {
    if (chosen) frame.current?.contentDocument?.querySelector(`[data-b="${CSS.escape(chosen)}"]`)?.scrollIntoView({ block: 'nearest' });
  }, [chosen]);

  return <iframe ref={frame} title={title} srcDoc={html} sandbox="allow-same-origin" onLoad={loaded} className="block size-full border-0 bg-transparent" />;
}
