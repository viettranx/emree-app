import { dayOf } from '../../lib/format';
import { placeTime } from '../../lib/time-zone';
import { t } from '../../lib/translate';

/** "Hôm nay", "Hôm qua", or the day: "15/12". */
export function changedDay(iso: string, now = new Date()): string {
  const { day } = placeTime(new Date(iso));
  const { day: today } = placeTime(now);
  const yesterday = new Date(Date.parse(today) - 86_400_000).toISOString().slice(0, 10);
  if (day === today) return t('knowledge.today');
  if (day === yesterday) return t('knowledge.yesterday');
  return dayOf(iso, now);
}
