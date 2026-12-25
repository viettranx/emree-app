import type { ComponentType } from 'react';
import { AnyTable, Products, Stock } from './goods-pictures';
import { INK } from './ink';
import { Ads, Budget, Cash, Debts, Sales } from './money-pictures';
import { Attendance, Customers, Minutes, Work } from './people-pictures';

const DRAWINGS: Record<string, ComponentType> = {
  'kinh-doanh': Sales, 'san-pham': Products, 'khach-hang': Customers, 'cong-no': Debts, 'tai-chinh': Cash, 'ngan-sach': Budget,
  'cong-viec': Work, 'cham-cong-luong': Attendance, 'bien-ban-hop': Minutes, 'ton-kho': Stock, 'quang-cao': Ads,
};

/** A small drawing of what the report looks like. One that was made from a template of the app looks like it. */
export function ReportPicture({ id, base }: { id: string; base: string }) {
  const Drawing = DRAWINGS[id] ?? DRAWINGS[base] ?? AnyTable;
  return (
    <svg viewBox="0 0 340 172" className="block w-full" aria-hidden>
      <rect x={0.5} y={0.5} width={339} height={171} rx={9} fill={INK.paper} stroke={INK.line} />
      <Drawing />
    </svg>
  );
}
