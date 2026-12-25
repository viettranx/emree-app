import { inLanguage, locale } from './language';
import { tellNumber } from './read-number';
import { placeTime } from './time-zone';
import { t } from './translate';

const NBSP = '\u00a0';
const UNITS = ['B', 'KB', 'MB', 'GB', 'TB'];

export function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < UNITS.length - 1) {
    value /= 1000;
    unit++;
  }
  return tellNumber(value, 1) + NBSP + UNITS[unit];
}

/** formatMemory counts memory the way it is sold: a machine with 16 GB has 16 × 1024³ bytes, and reports a little less. */
export function formatMemory(bytes: number, digits = 1): string {
  return tellNumber(bytes / 1024 ** 3, digits) + NBSP + 'GB';
}

/** formatCardMemory gives a card the size it is sold with. The driver keeps up to 2 % for itself, which makes 95 GB out of 96. */
export function formatCardMemory(bytes: number): string {
  const sold = Math.ceil(bytes / (4 * 1024 ** 3)) * 4 * 1024 ** 3;
  return formatMemory(bytes >= sold * 0.98 ? sold : bytes, 0);
}

/** formatDuration writes "40 giây", "12 phút" or "1 giờ 5 phút". */
export function formatDuration(seconds: number): string {
  if (seconds < 60) return t('time.seconds', { n: String(Math.max(1, Math.round(seconds))) });
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return t('time.minutes', { n: String(minutes) });
  return t('time.hours', { h: String(Math.floor(minutes / 60)), m: String(minutes % 60) });
}

/** formatDay writes "2026-12-24" as "24/12/2026", in English "24 Dec 2026". Without the year: "24/12", "24 Dec". */
export function formatDay(day: string, withYear = true): string {
  const [year = '', month = '', date = ''] = day.split('-');
  if (!date) return day;
  const name = new Intl.DateTimeFormat(locale(), { month: 'short', timeZone: 'UTC' });
  const parts = inLanguage([date, month], [String(Number(date)), name.format(Date.UTC(2000, Number(month) - 1))]);
  return [...parts, ...(withYear ? [year] : [])].join(inLanguage('/', ' '));
}

/** formatTime writes "09:14" today and the full moment on any other day. */
export function formatTime(iso: string, now = new Date()): string {
  const at = placeTime(new Date(iso));
  return at.day === placeTime(now).day ? at.clock : formatMoment(iso, now);
}

/** The day of a moment where the person is, with the year when it is not this one. */
export function dayOf(iso: string, now = new Date()): string {
  const { day } = placeTime(new Date(iso));
  return formatDay(day, day.slice(0, 4) !== placeTime(now).day.slice(0, 4));
}

/** formatMoment writes "21/12, 09:14", with the year when it is not this one. */
export const formatMoment = (iso: string, now = new Date()): string => `${dayOf(iso, now)}, ${placeTime(new Date(iso)).clock}`;
