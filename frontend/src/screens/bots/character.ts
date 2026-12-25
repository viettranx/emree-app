import { Access, type Bot, type Template } from '../../api/localai/internal/bots';
import { countLetters, formatCount, lettersOver } from '../../lib/count-letters';
import { t } from '../../lib/translate';
import { BUILT_IN_FACE } from './faces';

/** The limits of internal/bots/bots.go, in letters. */
export const MOST = { name: 40, about: 300, calls_self: 20, calls_you: 20, soul: 1500 };
type Text = keyof typeof MOST;
type Texts = Pick<Bot, Text>;

const PARTS = {
  identity: ['name', 'avatar', 'about', 'calls_self', 'calls_you'],
  soul: ['soul', 'template'],
  abilities: ['model', 'access', 'folders'],
} as const satisfies Record<string, (keyof Bot)[]>;
export type Part = keyof typeof PARTS;

/** Lists are the same when they hold the same, in whatever order. */
const flat = (value: Bot[keyof Bot]) => (Array.isArray(value) ? value.toSorted().join('\n') : value);

/** The cards of the editor in which something is different. */
export const changedParts = (before: Bot, now: Bot): Part[] => (Object.keys(PARTS) as Part[]).filter((part) => PARTS[part].some((key) => flat(before[key]) !== flat(now[key])));

/** Why this cannot be saved, or empty when it can. */
export function whyNotSaved(texts: Partial<Texts> & Pick<Texts, 'name' | 'soul'>): string {
  if (!countLetters(texts.name)) return t('bots.no_name');
  const over = lettersOver(texts.soul, MOST.soul);
  if (over) return tooLong(over);
  return (Object.keys(MOST) as Text[]).some((key) => lettersOver(texts[key] ?? '', MOST[key])) ? t('bots.too_long_other') : '';
}

export const tooLong = (over: number) => t('bots.too_long', { n: formatCount(over) });

/** What an assistant takes over from a template. Without one the person begins with nothing. */
export function fromTemplate(template: Template | undefined): Pick<Bot, 'name' | 'avatar' | 'about' | 'calls_self' | 'calls_you' | 'soul' | 'template'> {
  if (!template) return { name: t('bots.new_name'), avatar: BUILT_IN_FACE, about: '', calls_self: '', calls_you: '', soul: '', template: '' };
  const { id, name, avatar, about, calls_self, calls_you, soul } = template;
  return { name, avatar, about, calls_self, calls_you, soul, template: id };
}

/** What a new assistant may do. Every change is still asked first. */
export const NEW_ACCESS: Pick<Bot, 'access' | 'folders'> = { access: Access.Write, folders: [] };

/** How it speaks to the person, or empty when it follows them. */
export function addressLine({ calls_self: self, calls_you: you }: Pick<Bot, 'calls_self' | 'calls_you'>): string {
  if (self && you) return t('bots.calls_both', { self, you });
  if (self) return t('bots.calls_self_only', { self });
  return you ? t('bots.calls_you_only', { you }) : '';
}
