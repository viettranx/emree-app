import { plainText } from '../../lib/plain-text';

/** A stretch of a text. found: it is what the person looked for. */
export type Part = { text: string; found: boolean };

type Word = { from: number; to: number; plain: string };
const wordsOf = (text: string): Word[] => [...text.matchAll(/[\p{L}\p{M}\p{N}]+/gu)].map((match) => ({ from: match.index, to: match.index + match[0].length, plain: plainText(match[0]) }));

/**
 * Divides a text into what was found and the rest, however the accents were typed. Words that stand together in the search are
 * marked together, and single ones only where no two stand together: one syllable of Vietnamese without accents fits too much.
 * A short one ("và", "có") counts by itself only when nothing longer was looked for.
 */
export function markWords(text: string, search: string): Part[] {
  const wanted = wordsOf(search).map(({ plain }) => plain);
  const pairs = new Set(wanted.slice(1).map((word, i) => `${wanted[i]} ${word}`));
  const long = wanted.filter((word) => word.length > 2);
  const single = new Set(long.length ? long : wanted);
  const words = wordsOf(text);
  const joined = words.map(({ plain }, i) => i > 0 && pairs.has(`${words[i - 1]?.plain} ${plain}`));
  const together = joined.includes(true);

  const parts: Part[] = [];
  let at = 0;
  const add = (to: number, found: boolean) => {
    const last = parts.at(-1);
    if (to <= at) return;
    if (last?.found === found) last.text += text.slice(at, to);
    else parts.push({ text: text.slice(at, to), found });
    at = to;
  };
  words.forEach(({ from, to, plain }, i) => {
    if (!joined[i] && !joined[i + 1] && (together || !single.has(plain))) return;
    add(from, joined[i] === true); // the space between two words that belong together is marked too
    add(to, true);
  });
  add(text.length, false);
  return parts;
}

/** A piece without the signs that mark a heading in it. */
export const readable = (piece: string) => piece.replace(/^#{1,6}\s+/gm, '');

const BEFORE = 90; // letters that lead up to the first found word
const MOST = 280;

/** The part of a long text around the best place: the first one where words stand together, or else the first found word. */
export function shortened(parts: Part[]): Part[] {
  const best = parts.find(({ text, found }) => found && /\s/.test(text)) ?? parts.find(({ found }) => found);
  const text = parts.map((part) => part.text).join('');
  const start = best ? parts.slice(0, parts.indexOf(best)).reduce((sum, part) => sum + part.text.length, 0) : 0;
  const cut = start <= BEFORE ? 0 : text.indexOf(' ', start - BEFORE) + 1;
  const from = cut > start ? start : cut;
  const to = text.length - from <= MOST ? text.length : Math.max(text.lastIndexOf(' ', from + MOST), start + (best?.text.length ?? 0));

  let at = 0;
  const out = parts.flatMap(({ text: own, found }) => {
    const kept = own.slice(Math.max(0, from - at), Math.max(0, to - at));
    at += own.length;
    return kept ? [{ text: kept, found }] : [];
  });
  if (from > 0) out.unshift({ text: '… ', found: false });
  if (to < text.length) out.push({ text: ' …', found: false });
  return out;
}
