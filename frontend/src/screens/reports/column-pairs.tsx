import { Columns3 } from 'lucide-react';
import type { ReactNode } from 'react';
import { Fold } from '../../components/fold';
import { t } from '../../lib/translate';
import { ColumnPick } from './column-pick';
import type { ColumnSample, RoleColumn } from './report-api';

type Props = { roles: RoleColumn[]; columns: ColumnSample[]; busy: boolean; onChange: (role: string, column: string) => void; children?: ReactNode };

/** Which column the app took for what. Closed, because it is mostly right. */
export function ColumnPairs({ roles, columns, busy, onChange, children }: Props) {
  if (roles.length === 0) return null;
  return (
    <Fold title={t('report.pairs')} icon={Columns3}>
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)_minmax(0,1fr)] items-center gap-x-5 gap-y-1.5 text-[13px] [overflow-wrap:anywhere]">
        {(['report.pair_needs', 'report.pair_column', 'report.pair_sample'] as const).map((key) => <span key={key} className="text-[12.5px] text-text-muted">{t(key)}</span>)}
        {roles.map(({ id, name, needed, column, sample }) => (
          <div key={id} role="group" aria-label={name} className="contents">
            <span className="font-medium">{name}</span>
            <ColumnPick wide label={name} columns={columns} value={column} needed={needed} disabled={busy} onChange={(next) => onChange(id, next)} />
            <span className="truncate text-text-secondary" title={sample}>{sample}</span>
          </div>
        ))}
      </div>
      {children}
    </Fold>
  );
}
