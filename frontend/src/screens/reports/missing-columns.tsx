import { Check, Sparkles, TriangleAlert } from 'lucide-react';
import { Button } from '../../components/button';
import { t } from '../../lib/translate';
import { ColumnPick } from './column-pick';
import { ReportPicture } from './pictures/report-picture';
import type { Card, Instead, Opened } from './report-api';

type Props = { opened: Opened; busy: boolean; onChange: (role: string, column: string) => void; onInstead: (template: Card) => void };

/** Something the report cannot do without is not in the file: point at it, or take another template that fits. */
export function MissingColumns({ opened: { template, missing, columns, instead }, busy, onChange, onInstead }: Props) {
  const names = missing.map(({ name }) => name).join(', ');
  return (
    <>
      <section className="flex flex-col gap-3 rounded-[var(--radius-panel)] border border-warning/40 bg-warning/10 p-4">
        <div className="flex items-start gap-2.5">
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          <div className="min-w-0 [overflow-wrap:anywhere]">
            <b className="block text-[14.5px] font-semibold">{t('report.lacks', { names })}</b>
            <p className="text-[13px] leading-[1.6] text-text-secondary">{t('report.lacks_text', { name: template.name, columns: columns.map(({ name }) => name).join(', ') })}</p>
          </div>
        </div>
        <div className="flex flex-col gap-2 pl-[26px] text-[13px]">
          <span>{t('report.lacks_other_name')}</span>
          {missing.map(({ id, name }) => <span key={id} className="flex min-w-0 flex-wrap items-center gap-2.5"><b className="font-medium">{name}</b><ColumnPick needed label={name} columns={columns} value="" disabled={busy} onChange={(column) => onChange(id, column)} /></span>)}
        </div>
      </section>
      {instead.length > 0 && (
        <section className="flex flex-col gap-2.5">
          <h2 className="text-[15px] font-semibold">{t('report.instead')}</h2>
          {instead.map((one) => <InsteadRow key={one.template.id} instead={one} busy={busy} onUse={() => onInstead(one.template)} />)}
        </section>
      )}
    </>
  );
}

function InsteadRow({ instead: { template: { id, base, name }, fits, has }, busy, onUse }: { instead: Instead; busy: boolean; onUse: () => void }) {
  const Icon = fits ? Check : Sparkles;
  return (
    <div className="flex min-w-0 items-center gap-3.5 rounded-xl border border-border bg-surface-primary p-3">
      <span className="block w-[124px] shrink-0 overflow-hidden rounded-md [&_text]:hidden"><ReportPicture id={id} base={base} /></span>
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{name}</b>
        <span className="flex items-start gap-1.5 text-[13px] leading-[1.5] text-text-secondary"><Icon className={`mt-[3px] size-3.5 shrink-0 ${fits ? 'text-success' : 'text-accent'}`} aria-hidden />{fits ? t('report.instead_fits', { columns: has.join(', ') }) : t('report.instead_any')}</span>
      </div>
      <Button variant={fits ? 'primary' : 'secondary'} disabled={busy} onClick={onUse}>{t('report.instead_use')}</Button>
    </div>
  );
}
