import type { FileDropped } from './use-app-event';

/** Without this a file dropped on the window opens in the place of the app. Only a part of the page that says so takes files, and Go reads them. Go hands the name of the part back with them. */
export const takesFiles = (part: FileDropped['part']) => ({ 'data-file-drop-target': part });

export function blockFileDrop() {
  const block = (event: DragEvent) => {
    if (!event.dataTransfer?.types.includes('Files')) return;
    event.preventDefault();
    const takes = event.target instanceof Element && event.target.closest('[data-file-drop-target]');
    if (!takes) event.dataTransfer.dropEffect = 'none';
  };
  document.addEventListener('dragover', block);
  document.addEventListener('drop', block);
}
