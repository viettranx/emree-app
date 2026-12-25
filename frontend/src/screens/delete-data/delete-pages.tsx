import { CircleCheck, Trash2, TriangleAlert } from 'lucide-react';
import type { DeleteReport } from '../../api/localai/internal/api';
import { Note } from '../../components/note';
import { QuitButton } from '../../components/quit-button';
import { RemainsList } from '../../components/remains-list';
import { FullPage } from '../../layout/full-page';
import { t } from '../../lib/translate';

/** Nothing here can be pressed: the data must not be used meanwhile. Go sends no progress, so none is made up. */
export function DeletingPage() {
  return (
    <FullPage icon={Trash2} tone="info" title={t('delete.deleting_title')} text={t('delete.deleting_text')}>
      <div role="progressbar" aria-label={t('delete.deleting_title')} className="h-1.5 w-full overflow-hidden rounded-full bg-surface-tertiary">
        <div className="h-full w-1/3 animate-indeterminate rounded-full bg-accent" />
      </div>
    </FullPage>
  );
}

/** Without a report the page was opened again after deleting, and what remained is no longer known. */
export function DeletedPage({ report }: { report?: DeleteReport }) {
  if (!report) {
    return (
      <FullPage icon={CircleCheck} tone="ok" title={t('delete.deleted_title')} text={t('delete.deleted_text')}>
        <div><QuitButton /></div>
      </FullPage>
    );
  }
  if (report.quitting) return <FullPage icon={CircleCheck} tone="ok" title={t('delete.deleted_title')} text={t('delete.deleted_closing')} />;
  return (
    <FullPage icon={TriangleAlert} tone="warn" title={t('delete.remains_title')} text={t(report.failed.length > 0 ? 'delete.remains_failed_text' : 'delete.remains_text')}>
      {report.start_at_login && <Note tone="warn" icon={TriangleAlert}>{t('delete.remains_login')}</Note>}
      <RemainsList failed={report.failed} kept={report.kept} />
      <div><QuitButton /></div>
    </FullPage>
  );
}
