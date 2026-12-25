import type { Part } from './found-words';

export function MarkedText({ parts }: { parts: Part[] }) {
  return parts.map(({ text, found }, i) => (found ? <mark key={i} className="rounded bg-warning/25 px-0.5 text-text-primary">{text}</mark> : text));
}
