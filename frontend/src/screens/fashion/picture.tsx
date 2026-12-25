import { ImageOff } from 'lucide-react';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useFashionStore } from './fashion-context';
import type { Kind } from './fashion-store';

export const TALL = 'aspect-[3/4]';

export function Frame({ shape = TALL, ratio, className, children }: { shape?: string; /** Width by height, in place of shape. */ ratio?: number; className?: string; children: ReactNode }) {
  return <div style={ratio ? { aspectRatio: ratio } : undefined} className={cn('relative overflow-hidden rounded-xl border border-border bg-surface-tertiary', !ratio && shape, className)}>{children}</div>;
}

type Props = { kind: Kind; id?: string; /** Another one stands for another picture. */ version?: string; alt: string; className?: string };

export function Picture({ kind, id = '', version = '', alt, className }: Props) {
  const store = useFashionStore();
  const read = useCallback(() => store.picture(kind, id, version), [store, kind, id, version]);
  return <Fetched read={read} alt={alt} className={className} />;
}

/** A picture that Go keeps. It fills its frame. read keeps its identity as long as the picture is the same. */
export function Fetched({ read, alt, className }: { read: () => Promise<string>; alt: string; className?: string }) {
  const [shown, setShown] = useState<{ url: string; failed: boolean } | null>(null);
  useEffect(() => {
    let here = true;
    read().then(
      (url) => here && setShown({ url, failed: !url }),
      () => here && setShown({ url: '', failed: true }),
    );
    return () => void (here = false);
  }, [read]);
  if (shown?.failed) {
    return (
      <span className="grid size-full place-items-center p-2 text-center text-caption text-text-muted">
        <span className="flex flex-col items-center gap-1.5"><ImageOff className="size-5" aria-hidden />{t('fashion.no_picture')}</span>
      </span>
    );
  }
  return shown && <img src={shown.url} alt={alt} draggable={false} className={cn('absolute inset-0 size-full object-cover', className)} />;
}

const CLOSE = 2.6;

/** A picture that comes closer where it is clicked, and goes back with the next click. mark lies on the whole picture only, so that it hides no detail. */
export function ClosePicture({ children, label, mark }: { children: ReactNode; label: string; mark?: ReactNode }) {
  const [at, setAt] = useState<string | null>(null);
  return (
    <button
      type="button"
      aria-pressed={at !== null}
      aria-label={t(at ? 'fashion.whole' : 'fashion.closer', { name: label })}
      onClick={(event) => {
        const box = event.currentTarget.getBoundingClientRect();
        const mouse = event.detail > 0; // the keyboard has no place to point at
        setAt(at ? null : mouse ? `${((event.clientX - box.left) / box.width) * 100}% ${((event.clientY - box.top) / box.height) * 100}%` : '50% 50%');
      }}
      className={cn('absolute inset-0 overflow-hidden rounded-xl', at ? 'cursor-zoom-out' : 'cursor-zoom-in', FOCUS)}
    >
      <span className="absolute inset-0 transition-transform duration-300 motion-reduce:transition-none" style={at ? { transform: `scale(${CLOSE})`, transformOrigin: at } : undefined}>{children}</span>
      {!at && mark}
    </button>
  );
}

export const AIMark = () => <span className="pointer-events-none absolute bottom-2 left-2 rounded-md bg-black/65 px-1.5 py-0.5 text-[12px] font-medium text-white">{t('fashion.ai_mark')}</span>;
