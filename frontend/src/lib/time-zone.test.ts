import { afterEach, expect, test } from 'vitest';
import { changedDay } from '../screens/knowledge/changed-day';
import { formatMoment, formatTime } from './format';
import { AUTO, placeTime, setTimeZone, zoneOptions } from './time-zone';

afterEach(() => setTimeZone(AUTO));

const evening = '2026-12-31T17:30:00Z';

test('times are told where the person is', () => {
  const now = new Date('2026-12-31T18:00:00Z');
  setTimeZone('Asia/Ho_Chi_Minh');
  expect([formatTime(evening, now), formatMoment(evening, now), changedDay(evening, now)]).toEqual(['00:30', '01/01, 00:30', 'Hôm nay']);
  setTimeZone('America/New_York');
  expect([formatMoment(evening, now), formatMoment(evening, new Date('2027-01-01T06:00:00Z'))]).toEqual(['31/12, 12:30', '31/12/2026, 12:30']);
  expect(changedDay(evening, new Date('2027-01-01T06:00:00Z'))).toBe('Hôm qua');
});

test('an unknown zone follows the computer', () => {
  setTimeZone('Nowhere/Town');
  const at = new Date(2026, 11, 4, 9, 14);
  expect(placeTime(at)).toEqual({ day: '2026-12-04', clock: '09:14' });
});

test('every zone can be read and has its own name', () => {
  const options = zoneOptions(AUTO, new Date('2026-12-25T00:00:00Z'));
  expect(options).toHaveLength(41);
  expect(new Set(options.map(({ label }) => label)).size).toBe(41);
  expect(options.map(({ label }) => label)).toContain('Việt Nam (GMT+7)');
  // One that was set elsewhere stays to be seen.
  expect(zoneOptions('America/Bogota').at(-1)?.label).toBe('Bogota (GMT-5)');
});
