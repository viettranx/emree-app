import { t, type TextKey } from './translate';

/** Follows the computer. */
export const AUTO = 'auto';

/** One place people know for every zone that is common, so that nobody has to look through hundreds of names. */
const PLACES = [
  'Pacific/Honolulu', 'America/Anchorage', 'America/Los_Angeles', 'America/Denver', 'America/Chicago', 'America/New_York', 'America/Halifax', 'America/St_Johns',
  'America/Sao_Paulo', 'Atlantic/Azores', 'Europe/London', 'Europe/Paris', 'Africa/Johannesburg', 'Europe/Athens', 'Europe/Istanbul', 'Europe/Moscow', 'Asia/Riyadh',
  'Asia/Tehran', 'Asia/Dubai', 'Asia/Kabul', 'Asia/Karachi', 'Asia/Kolkata', 'Asia/Kathmandu', 'Asia/Dhaka', 'Asia/Yangon', 'Asia/Ho_Chi_Minh', 'Asia/Bangkok',
  'Asia/Jakarta', 'Asia/Shanghai', 'Asia/Hong_Kong', 'Asia/Taipei', 'Asia/Singapore', 'Asia/Manila', 'Australia/Perth', 'Asia/Seoul', 'Asia/Tokyo',
  'Australia/Adelaide', 'Australia/Brisbane', 'Australia/Sydney', 'Pacific/Auckland',
] as const;
type Place = (typeof PLACES)[number];

/** Systems still give some places their old names. */
const OLD_NAMES: Record<string, Place> = { 'Asia/Saigon': 'Asia/Ho_Chi_Minh', 'Asia/Calcutta': 'Asia/Kolkata', 'Asia/Katmandu': 'Asia/Kathmandu', 'Asia/Rangoon': 'Asia/Yangon' };

let chosen: string | undefined;

/** The setting. A zone this computer does not know is as good as none. */
export function setTimeZone(setting: unknown) {
  chosen = typeof setting === 'string' && setting !== AUTO && known(setting) ? setting : undefined;
}

function known(zone: string): boolean {
  try {
    return !!new Intl.DateTimeFormat('en-US', { timeZone: zone });
  } catch {
    return false;
  }
}

/** The day and the clock of a moment where the person is: "2026-12-24" and "09:14". */
export function placeTime(at: Date): { day: string; clock: string } {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone: chosen, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(at);
  const of = (type: Intl.DateTimeFormatPartTypes) => parts.find((part) => part.type === type)?.value ?? '';
  return { day: `${of('year')}-${of('month')}-${of('day')}`, clock: `${of('hour')}:${of('minute')}` };
}

/** "GMT+7" */
const offsetOf = (zone: string, at: Date) => new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'shortOffset' }).formatToParts(at).find(({ type }) => type === 'timeZoneName')?.value ?? '';

/** "Việt Nam (GMT+7)". A place without a name of ours is called as the system calls it. */
function nameOf(zone: string, at: Date): string {
  const id = OLD_NAMES[zone] ?? zone;
  const place = PLACES.find((one) => one === id);
  return `${place ? t(`zone.${place}` satisfies TextKey) : id.split('/').at(-1)?.replaceAll('_', ' ')} (${offsetOf(zone, at)})`;
}

/** What can be chosen, from west to east, after the choice to follow the computer. */
export function zoneOptions(setting: string, at = new Date()): { value: string; label: string }[] {
  const mine = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const others: string[] = PLACES.filter(known);
  if (setting !== AUTO && !others.includes(setting) && known(setting)) others.push(setting);
  return [{ value: AUTO, label: t('general.time_zone_auto', { place: nameOf(mine, at) }) }, ...others.map((value) => ({ value, label: nameOf(value, at) }))];
}
