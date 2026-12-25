import { SettingsService } from '../api/localai/internal/api';

/** The languages of the app, each with the name it gives itself: whoever chose the wrong one must still find the way back. */
export const LANGUAGE_NAMES = { vi: 'Tiếng Việt', en: 'English' } as const;
export type Language = keyof typeof LANGUAGE_NAMES;

const SETTING = 'app.language';
const REMEMBERED = 'language';
/** The page was loaded again because the language was changed. */
const CHANGED = 'language-changed';
/** So long the page waits for the setting before it shows itself in the language of the last time. */
const PATIENCE = 1000;

let chosen: Language = 'vi';
let changed: number | null = null;

export const language = (): Language => chosen;
/** For Intl. */
export const locale = () => (chosen === 'en' ? 'en-US' : 'vi-VN');
/** One of two values: the Vietnamese or the English one. */
export const inLanguage = <T>(vi: T, en: T): T => (chosen === 'en' ? en : vi);
/** Whether the person has just changed the language, and so wants to be where they did it. */
export const languageWasChanged = () => changed !== null;
/** The step of the first start they did it on. */
export const stepOfChange = () => changed;

/** Has to come before the rest of the page is loaded: some of its texts are looked up only once. */
export function setLanguage(to: Language) {
  chosen = to;
  document.documentElement.lang = to;
}

const asLanguage = (value: unknown): Language | null => (value === 'vi' || value === 'en' ? value : null);

/** The browser's own memory can be switched off. Then nothing is remembered, and nothing breaks. */
function quietly<T>(use: () => T): T | null {
  try {
    return use();
  } catch {
    return null;
  }
}
const remember = (now: Language) => quietly(() => localStorage.setItem(REMEMBERED, now));

/** The setting, or null when the data is not open or the call fails. */
async function askForLanguage(): Promise<Language | null> {
  try {
    const { ok, data } = await SettingsService.GetAll();
    return ok ? asLanguage(data?.[SETTING]) : null;
  } catch {
    return null;
  }
}

/** Finds out the language and sets it. */
export async function startLanguage() {
  const step = quietly(() => sessionStorage.getItem(CHANGED));
  changed = step ? Number(step) || 1 : null;
  quietly(() => sessionStorage.removeItem(CHANGED));
  const asked = askForLanguage();
  const now = await Promise.race([asked, new Promise<null>((resolve) => setTimeout(resolve, PATIENCE, null))]);
  setLanguage(now ?? asLanguage(quietly(() => localStorage.getItem(REMEMBERED))) ?? 'vi');
  if (now) remember(now);
  else if (chosen !== 'vi') await Promise.race([SettingsService.UseLanguage(chosen), new Promise((resolve) => setTimeout(resolve, PATIENCE))]).catch(() => {}); // Go then tells in it why the data is not open
  // An answer that came late may be another language than the one shown.
  if (!now) void asked.then((late) => {
    if (!late) return;
    remember(late);
    if (late !== chosen) location.reload();
  });
}

/** After the setting is saved. The page is loaded again, so that nothing keeps a text of the other language. */
export function reloadIn(to: Language, step = 1) {
  remember(to);
  quietly(() => sessionStorage.setItem(CHANGED, String(step)));
  location.reload();
}
