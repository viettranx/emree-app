import { createContext, Fragment, use } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';

/** Figures and days of an answer that stand in nothing it was given, as Go found them. It may have worked them out, so they are not called wrong. */
export const Doubts = createContext<string[]>([]);

const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/\s+/g, '\\s+');
// A figure with a unit behind it is another figure than the bare one: "45" was not found, "45 triệu" may have been.
const UNIT = String.raw`\s*(?:%|(?:phần trăm|percent|nghìn|ngàn|triệu|tỷ|tỉ|tr|k|thousand|million|billion)(?![\p{L}\d]))`;

/** Words in which the doubted figures are underlined. */
export function Doubted({ text }: { text: string }) {
  const doubts = use(Doubts);
  if (doubts.length === 0) return text;
  const any = [...doubts].sort((a, b) => b.length - a.length).map((one) => escaped(one) + (/\d$/.test(one) ? `(?!${UNIT})` : '')).join('|');
  return text.normalize('NFC').split(new RegExp(`(?<!\\d|\\d[.,/-])(${any})(?!\\d|[.,/-]\\d)`, 'giu')).map((part, i) =>
    i % 2 ? (
      <span key={i} tabIndex={0} data-tip={t('chat.doubt')} aria-description={t('chat.doubt')} className={cn('cursor-help rounded-sm underline decoration-warning decoration-dotted decoration-2 underline-offset-4', FOCUS)}>{part}</span>
    ) : <Fragment key={i}>{part}</Fragment>,
  );
}
