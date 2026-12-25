import { useCallback } from 'react';
import { WorkflowService } from '../api/localai/internal/api';
import type { FileRef } from '../api/localai/internal/flow';
import { unwrap } from '../lib/call';
import { cn } from '../lib/class-names';
import { useCall } from '../lib/use-call';
import { FileBadge } from './file-badge';

export const isPicture = (name: string) => /\.(png|jpe?g|webp)$/i.test(name);

/** A chosen photo as a small picture; the badge of its kind for every other file, and until the picture is there. */
export function FileThumb({ file, large = false }: { file: FileRef; large?: boolean }) {
  return isPicture(file.name) ? <Thumb file={file} large={large} /> : <FileBadge name={file.name} />;
}

function Thumb({ file: { id, name, size }, large }: { file: FileRef; large: boolean }) {
  const { state } = useCall(useCallback(() => unwrap(WorkflowService.Thumb({ id, name, size }), ''), [id, name, size]));
  if (state.status !== 'ready' || !state.data) return <FileBadge name={name} />;
  return <img src={state.data} alt="" draggable={false} className={cn('shrink-0 object-cover', large ? 'size-full' : 'size-10 rounded-lg border border-border')} />;
}
