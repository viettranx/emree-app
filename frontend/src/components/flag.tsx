import { useId } from 'react';
import type { Language } from '../lib/language';

/** The flag that stands for a language. It only decorates the name beside it. */
export function Flag({ of }: { of: Language }) {
  return (
    <svg viewBox="0 0 60 40" className="h-3.5 w-[21px] shrink-0 rounded-[3px] ring-1 ring-black/15 dark:ring-white/20" aria-hidden data-flag={of}>
      {of === 'vi' ? <Vietnam /> : <Britain />}
    </svg>
  );
}

const Vietnam = () => (
  <>
    <path fill="#DA251D" d="M0 0h60v40H0z" />
    <path fill="#FF0" d="M30 8l2.69 8.29h8.72l-7.05 5.13 2.69 8.29L30 24.58l-7.05 5.13 2.69-8.29-7.05-5.13h8.72z" />
  </>
);

function Britain() {
  const id = useId();
  return (
    <>
      <clipPath id={id}><path d="M30 20h30v20zv20H0zH0V0zV0h30z" /></clipPath>
      <path fill="#012169" d="M0 0h60v40H0z" />
      <path stroke="#fff" strokeWidth="8" d="M0 0l60 40M60 0L0 40" />
      <path stroke="#C8102E" strokeWidth="5" clipPath={`url(#${id})`} d="M0 0l60 40M60 0L0 40" />
      <path stroke="#fff" strokeWidth="13" d="M30 0v40M0 20h60" />
      <path stroke="#C8102E" strokeWidth="8" d="M30 0v40M0 20h60" />
    </>
  );
}
