export const cn = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(' ');

export const FOCUS =
  'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-1 focus-visible:ring-offset-surface-primary';

export const TONE = {
  ok: 'text-success',
  warn: 'text-warning',
  err: 'text-error',
  info: 'text-info',
  accent: 'text-accent',
  muted: 'text-text-muted',
} as const;
