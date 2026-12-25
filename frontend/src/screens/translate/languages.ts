import type { Languages } from '../../api/localai/internal/api';
import { t, type TextKey } from '../../lib/translate';

/** The languages of internal/workflows/translate/language.go. An empty source means that the app finds out itself. */
const NAMES: Record<string, TextKey> = { vi: 'language.vi', en: 'language.en', zh: 'language.zh', ja: 'language.ja', ko: 'language.ko' };

export const LANGUAGES = Object.entries(NAMES).map(([value, name]) => ({ value, label: t(name) }));

export function languageName(code: string): string {
  const name = NAMES[code];
  return name ? t(name) : code;
}

/** "Tiếng Anh sang Tiếng Việt", or only the second half while the first is not known. */
export function tellLanguages({ source, target }: Languages): string {
  return source ? t('translate.from_to', { from: languageName(source), to: languageName(target) }) : t('translate.to_only', { to: languageName(target) });
}

/** Both sides never hold the same language: taking the one from the other side swaps them. */
export function withSource({ source, target }: Languages, next: string): Languages {
  if (next !== target) return { source: next, target };
  return { source: next, target: source || (next === 'vi' ? 'en' : 'vi') };
}

export function withTarget({ source, target }: Languages, next: string): Languages {
  return { source: next === source ? target : source, target: next };
}
