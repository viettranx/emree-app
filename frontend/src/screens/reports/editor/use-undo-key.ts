import { useEffect, useEffectEvent } from 'react';

/** Command or Control and Z takes the last change back, but never while something is typed or a dialog is open. */
export function useUndoKey(active: boolean, undo: () => void) {
  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const typing = event.target instanceof HTMLElement && event.target.closest('input, textarea, [role=dialog], [role=alertdialog]');
    if (!active || typing || event.shiftKey || !(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 'z' || document.getElementById('win')?.inert) return;
    event.preventDefault();
    undo();
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => onKey(event);
    document.addEventListener('keydown', listen);
    return () => document.removeEventListener('keydown', listen);
  }, []);
}
