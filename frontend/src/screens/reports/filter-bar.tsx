import { Building2, CalendarDays, Check, Filter as FilterIcon, GitCompare, Megaphone, MonitorSmartphone, Package, Route, Tag, UserRound, Users, X, type LucideIcon } from 'lucide-react';
import { useState } from 'react';
import { IconButton } from '../../components/icon-button';
import { MenuList } from '../../components/menu';
import { PickButton } from '../../components/pick-button';
import { t } from '../../lib/translate';
import { DatesDialog } from './dates-dialog';
import { DimensionList } from './dimension-list';
import { PageNotes } from './page-notes';
import { RemarkState } from './remark-state';
import type { Page } from './report-api';
import { tellDays } from './report-text';
import { useReportsStore, useSession } from './reports-context';

/** The days the person names, in internal/report. */
export const OWN_DAYS = 'custom';

const ICONS: Record<string, LucideIcon> = { branch: Building2, channel: Route, staff: UserRound, platform: MonitorSmartphone, campaign: Megaphone, customer: Users, product: Package };

/** What the report is about. Every change makes the page again. */
export function FilterBar({ page }: { page: Page }) {
  const { session } = useReportsStore();
  const filter = useSession((state) => state.filter);
  const [dates, setDates] = useState(false);
  const { only, where } = filter;
  const { periods, period, compares, compare, dimensions, notes } = page;
  const shown = period === OWN_DAYS ? tellDays(filter.from, filter.to) : (periods.find(({ id }) => id === period)?.name ?? '');
  const against = compares.find(({ id }) => id === compare);
  const chosen = (values: string[] = []) => (values.length === 0 ? t('report.all') : values.length === 1 ? (values[0] ?? '') : t('report.several', { n: String(values.length) }));
  return (
    <div role="group" aria-label={t('report.filters')} className="flex shrink-0 flex-wrap items-center gap-2 border-b border-border px-4 py-2.5">
      {(periods.length > 0 || shown) && (
        <PickButton label={t('report.period')} value={shown} icon={CalendarDays}>
          {(trigger, close) => (
            <MenuList
              label={t('report.period')}
              trigger={trigger}
              onClose={close}
              items={[
                ...periods.filter(({ id }) => id !== OWN_DAYS).map(({ id, name, range }) => ({ label: name, hint: range, icon: Check, checked: id === period, onSelect: () => session.change({ period: id, from: '', to: '' }) })),
                { label: t('report.own_days'), icon: period === OWN_DAYS ? Check : CalendarDays, checked: period === OWN_DAYS || undefined, separated: true, onSelect: () => setDates(true) },
              ]}
            />
          )}
        </PickButton>
      )}
      {compares.length > 0 && (
        <PickButton label={t('report.against')} value={against?.none ? t('report.no_numbers') : against?.range || against?.name || ''} icon={GitCompare}>
          {(trigger, close) => (
            <MenuList
              label={t('report.against')}
              trigger={trigger}
              onClose={close}
              items={compares.map(({ id, name, range, none }) => ({ label: name, hint: none ? t('report.no_numbers_then') : range, icon: Check, checked: id === compare, onSelect: () => session.change({ compare: id }) }))}
            />
          )}
        </PickButton>
      )}
      {dimensions.filter(({ role }) => role !== only?.role).map(({ role, name, values }) => (
        <PickButton key={role} label={name} value={chosen(where[role])} icon={ICONS[role] ?? Tag} on={!!where[role]?.length}>
          {(trigger, close) => <DimensionList name={name} values={values} chosen={where[role] ?? []} trigger={trigger} onClose={close} onChange={(next) => session.change({ where: { ...where, [role]: next } })} />}
        </PickButton>
      ))}
      {only && (
        <span className="inline-flex min-h-9 max-w-full items-center gap-1 rounded-[var(--radius-control)] border border-accent bg-accent/10 pl-3 pr-1 text-[13px] font-medium text-accent-text">
          <FilterIcon className="size-3.5 shrink-0" aria-hidden />
          <span className="min-w-0 truncate px-1" title={only.value}>{t('report.only', { name: only.value })}</span>
          <IconButton size="sm" icon={X} label={t('report.only_off')} className="size-7!" onClick={() => session.change({ only: null })} />
        </span>
      )}
      <span className="ml-auto flex shrink-0 items-center gap-2">
        <RemarkState empty={page.empty !== null} />
        {notes.length > 0 && <PageNotes notes={notes} />}
      </span>
      {dates && <DatesDialog first={page.empty?.first} last={page.empty?.last} from={filter.from} to={filter.to} onClose={() => setDates(false)} onDone={(from, to) => session.change({ period: OWN_DAYS, from, to })} />}
    </div>
  );
}
