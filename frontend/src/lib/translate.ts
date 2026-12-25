import en from '../i18n/en.json';
import vi from '../i18n/vi.json';
import { language, type Language } from './language';

export type TextKey = keyof typeof vi;

/** A key that English does not have fails the typecheck here. */
const TEXTS: Record<Language, Record<TextKey, string>> = { vi, en };

/** t returns a text in the chosen language. {name} is filled from values; {n|file|files} is the word that fits n. */
export function t(key: TextKey, values: Record<string, string> = {}): string {
  return TEXTS[language()][key].replace(/\{(\w+)(?:\|([^{}|]*)\|([^{}|]*))?\}/g, (whole, name: string, one?: string, many?: string) => {
    const value = values[name];
    if (value === undefined) return whole;
    if (one === undefined || many === undefined) return value;
    return value === '1' ? one : many;
  });
}
