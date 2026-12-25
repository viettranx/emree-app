import { useCallback } from 'react';
import type { Drawing } from '../../api/localai/internal/fashion';
import { Fetched } from '../fashion/picture';
import { usePicturesStore } from './pictures-context';

/** A finished picture, or with n from 1 on a photo it was made of. It fills its frame. */
export function Drawn({ drawing: { id, words }, n = 0, alt = words, className }: { drawing: Drawing; n?: number; alt?: string; className?: string }) {
  const store = usePicturesStore();
  const read = useCallback(() => store.picture(id, n), [store, id, n]);
  return <Fetched read={read} alt={alt} className={className} />;
}
