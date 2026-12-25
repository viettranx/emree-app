import { Eye, FileSpreadsheet, FolderOpen } from 'lucide-react';
import { Button } from '../../components/button';
import { takesFiles } from '../../lib/block-file-drop';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { ReportPicture } from './pictures/report-picture';
import type { Card } from './report-api';
import { useReportsStore } from './reports-context';

type Props = { template: Card; busy: boolean; onPick: () => void };

/** No file yet: where to get one, what it has to hold, and a look at the report before. */
export function PickStep({ template, busy, onPick }: Props) {
  const store = useReportsStore();
  const { busy: opening, run } = useAction();
  const { id, base, needs, wants } = template;
  return (
    <>
      <div {...takesFiles('report')} className="[&.file-drop-target-active]:border-accent [&.file-drop-target-active]:bg-accent/10 flex flex-col items-center gap-2 rounded-[var(--radius-panel)] border-[1.5px] border-dashed border-text-muted/60 bg-surface-primary px-5 py-10 text-center">
        <FileSpreadsheet className="size-8 text-accent" aria-hidden />
        <b className="text-[15px] font-semibold">{t('report.pick_title')}</b>
        <span className="text-balance text-[13px] text-text-secondary">{t('report.pick_text')}</span>
        <Button variant="primary" icon={FolderOpen} className="mt-2" loading={busy} onClick={onPick}>{t(busy ? 'report.reading' : 'document.pick')}</Button>
      </div>
      <div className="flex items-center gap-4 rounded-xl border border-border bg-surface-primary p-3.5">
        <span className="block w-[124px] shrink-0 overflow-hidden rounded-md [&_text]:hidden"><ReportPicture id={id} base={base} /></span>
        <div className="min-w-0 flex-1 text-[13px] leading-[1.6]">
          {needs.length > 0 && <p><b className="font-semibold">{t('report.needs')}</b> {needs.join(', ')}</p>}
          {wants.length > 0 && <p className="text-text-secondary"><b className="font-semibold">{t('report.wants')}</b> {wants.join(', ')}</p>}
        </div>
        <Button icon={Eye} loading={opening} disabled={busy} onClick={() => void run(() => store.openSample(id))}>{t('report.try_short')}</Button>
      </div>
      <p className="text-center text-[13px] text-text-muted">{t('report.stays')}</p>
    </>
  );
}
