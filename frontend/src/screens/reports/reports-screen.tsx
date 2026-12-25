import { DraftEditor } from './editor/draft-editor';
import { FilePage } from './file-page';
import { ReportPage } from './report-page';
import { useReports, useSession } from './reports-context';
import { ReportsLibrary } from './reports-library';

/** "Báo cáo": from a template and a spreadsheet to a page that can be sent. */
export function ReportsScreen() {
  const view = useReports((state) => state.view);
  const opened = useSession((state) => state.opened);
  if (view.name === 'file') return <FilePage key={view.template.id} template={view.template} />;
  if (view.name === 'report' && opened) return <ReportPage key={opened.session} opened={opened} />;
  if (view.name === 'edit') return <DraftEditor key={view.editing.id} editing={view.editing} />;
  return <ReportsLibrary />;
}
