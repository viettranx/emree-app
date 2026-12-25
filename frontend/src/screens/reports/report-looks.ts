import { Banknote, CalendarDays, ChartColumn, FileChartColumn, Flag, HandCoins, Hash, LayoutDashboard, Lightbulb, List, ListChecks, Megaphone, NotebookPen, Package, Receipt, Rows3, Scale, StickyNote, Table2, TrendingDown, Users, Wallet, Warehouse, type LucideIcon } from 'lucide-react';

/** The icons Go names in its templates and in the parts of a report. A name that is not here gets the common one. */
const ICONS: Record<string, LucideIcon> = {
  banknote: Banknote, 'calendar-days': CalendarDays, 'chart-column': ChartColumn, 'file-chart-column': FileChartColumn, flag: Flag, 'hand-coins': HandCoins, hash: Hash, lightbulb: Lightbulb, list: List,
  'list-checks': ListChecks, megaphone: Megaphone, 'notebook-pen': NotebookPen, package: Package, receipt: Receipt, 'rows-3': Rows3, scale: Scale, 'sticky-note': StickyNote, 'table-2': Table2,
  'trending-down': TrendingDown, users: Users, wallet: Wallet, warehouse: Warehouse,
};
export const iconOf = (name: string): LucideIcon => ICONS[name] ?? LayoutDashboard;

/** Colour says which area a template belongs to. */
const AREAS: Record<string, { ground: string; ink: string }> = {
  sales: { ground: 'bg-accent/10', ink: 'text-accent' },
  money: { ground: 'bg-success/10', ink: 'text-success-text' },
  people: { ground: 'bg-cat-audio/15', ink: 'text-cat-audio' },
};
export const lookOf = (area: string) => AREAS[area] ?? { ground: 'bg-cat-image/10', ink: 'text-cat-image' };
