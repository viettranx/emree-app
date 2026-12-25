import { tellNumber } from './read-number';

/** Counts the way Go does: by whole signs, without the space round the text. "😀" is one, although JavaScript stores it as two. */
export const countLetters = (text: string) => [...text.trim()].length;

/** How many letters have to go before the text fits. */
export const lettersOver = (text: string, most: number) => Math.max(0, countLetters(text) - most);

export const formatCount = (n: number) => tellNumber(n);
