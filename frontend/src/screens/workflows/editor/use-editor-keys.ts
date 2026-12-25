import { useEffect, useEffectEvent } from 'react';
import { useToast } from '../../../components/toast';
import { t } from '../../../lib/translate';
import { indexOfNote, noteId } from './canvas-nodes';
import { duplicate } from './edit-graph';
import { useEditorStore } from './editor-context';
import { isFixed, shownGraph } from './editor-store';

/** Whether the keys belong to something that is being typed. */
const isTyping = (target: EventTarget | null) => target instanceof HTMLElement && (target.isContentEditable || target.closest('input, textarea, [contenteditable=true], [role=menu], [role=dialog], [role=alertdialog]') !== null);

/** The shortcuts of the canvas. They never act while a word is typed or composed, or while a dialog is open. */
export function useEditorKeys() {
  const store = useEditorStore();
  const toast = useToast();
  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || isTyping(event.target) || document.getElementById('win')?.inert) return;
    const graph = shownGraph(store.state);
    const fixed = isFixed(store.state);
    const nodes = store.state.nodes.filter((id) => indexOfNote(id) < 0);
    const command = event.metaKey || event.ctrlKey;
    const key = event.key.toLowerCase();
    if (command && key === 'a') store.select([...graph.nodes.map(({ id }) => id), ...(graph.notes ?? []).map((_, i) => noteId(i))]);
    else if (fixed) return;
    else if (key === 'delete' || key === 'backspace') {
      // A focused button uses these keys for nothing, so they always mean the chosen things.
      if (store.state.nodes.length + store.state.wires.length === 0) return;
      store.removeSelected();
    } else if (command && key === 'z') (event.shiftKey ? store.redo : store.undo)();
    else if (command && key === 'y') store.redo();
    else if (command && key === 'd' && nodes.length > 0) {
      const made = duplicate(graph, nodes);
      if (!made) toast(t('flow.full'), 'err');
      else {
        store.edit(() => made.graph);
        store.select(made.ids);
      }
    } else return;
    event.preventDefault();
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => onKey(event);
    document.addEventListener('keydown', listen);
    return () => document.removeEventListener('keydown', listen);
  }, []);
}
