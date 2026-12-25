import { inLanguage, locale } from './language';

const formats = new Map<number, Intl.NumberFormat>();

/** A number the way it is written in the chosen language: "1.500,5" or "1,500.5". */
export function tellNumber(value: number, digits = 6): string {
  const format = formats.get(digits) ?? new Intl.NumberFormat(locale(), { maximumFractionDigits: digits });
  formats.set(digits, format);
  return format.format(value);
}

/**
 * Reads a number the way it is typed here: "1.500" is fifteen hundred, "1,5" and "1.5" are one and a half.
 * In English "1,500" is fifteen hundred. Undefined when it is none.
 */
export function readNumber(text: string): number | undefined {
  const typed = text.replace(/\s/g, '');
  const grouped = inLanguage(/^-?[1-9]\d{0,2}(\.\d{3})+(,\d*)?$/, /^-?[1-9]\d{0,2}(,\d{3})+(\.\d*)?$/).test(typed);
  const plain = (grouped ? typed.replaceAll(inLanguage('.', ','), '') : typed).replace(',', '.');
  return /^-?(\d+\.?\d*|\.\d+)$/.test(plain) ? Number(plain) : undefined;
}
