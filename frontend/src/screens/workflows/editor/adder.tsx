import { useEffect, useLayoutEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import type { Manifest } from '../../../api/localai/internal/flow';
import { t } from '../../../lib/translate';
import { tellKinds } from '../looks';
import { kindsAt, nodesFor, type LooseEnd } from './connect';
import { useEditorStore } from './editor-context';
import { NodeSearch } from './node-search';

/** x and y: where in the window; pos: the same place on the canvas; end: the wire that was let go there. */
export type AdderPlace = { x: number; y: number; pos: [number, number]; end: LooseEnd | null };

const EDGE = 8;

/** A small list of nodes right where the next one should stand. After a wire was let go it only has what takes it. */
export function Adder({ place, onPick, onClose }: { place: AdderPlace; onPick: (manifest: Manifest) => void; onClose: () => void }) {
  const store = useEditorStore();
  const box = useRef<HTMLDivElement>(null);
  const { x, y, end } = place;
  const kinds = end ? kindsAt(store.graph, store.manifests, end, store.state.plugs) : [];
  const manifests = end ? nodesFor(store.manifests, end.side, kinds) : store.manifests;
  const label = !end || kinds.length === 0 ? t('flow.find_node') : t(end.side === 'out' ? 'flow.find_taker' : 'flow.find_giver', { kind: tellKinds(kinds).toLowerCase() });

  useLayoutEffect(() => {
    if (!box.current) return;
    const { offsetWidth: width, offsetHeight: height, style } = box.current;
    style.left = `${Math.max(EDGE, Math.min(x, innerWidth - width - EDGE))}px`;
    style.top = `${Math.max(EDGE, Math.min(y, innerHeight - height - EDGE))}px`;
  }, [x, y]);
  useEffect(() => {
    const before = document.activeElement;
    const outside = (event: Event) => event.target instanceof Node && !box.current?.contains(event.target) && onClose();
    document.addEventListener('pointerdown', outside);
    return () => {
      document.removeEventListener('pointerdown', outside);
      if (before instanceof HTMLElement && before.isConnected) before.focus();
    };
  }, [onClose]);

  return createPortal(
    <div ref={box} role="dialog" aria-label={label} className="fixed left-0 top-0 z-[60] flex h-[360px] max-h-[calc(100vh-16px)] w-[280px] animate-overlay-in flex-col rounded-xl border border-border bg-surface-popover shadow-[var(--shadow-2)]">
      <NodeSearch manifests={manifests} label={label} autoFocus onPick={onPick} onEscape={onClose} />
    </div>,
    document.body,
  );
}
