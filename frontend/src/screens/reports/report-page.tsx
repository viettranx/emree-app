import { ChevronDown, Download, FileCode, FileText, FlaskConical, Pencil, TriangleAlert } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Checkbox } from '../../components/checkbox';
import { MenuList } from '../../components/menu';
import { StateIcon } from '../../components/state-icon';
import { useToast } from '../../components/toast';
import { PageHeader, PANEL } from '../../layout/page-panel';
import { asTheme, useDark } from '../../lib/apply-theme';
import { formatBytes } from '../../lib/format';
import { useSetting } from '../../lib/settings-context';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { FilterBar, OWN_DAYS } from './filter-bar';
import { NoRows } from './no-rows';
import type { Opened } from './report-api';
import { ReportFrame } from './report-frame';
import { useReportsStore, useSession } from './reports-context';

/** The report of the open file: the page Go made, and what the person can do with it. */
export function ReportPage({ opened }: { opened: Opened }) {
  const store = useReportsStore();
  const { session } = store;
  const page = useSession((state) => state.page);
  const failed = useSession((state) => state.failed);
  const loading = useSession((state) => state.loading);
  const detail = useSession((state) => state.filter.detail);
  const dark = useDark(asTheme(useSetting('ui.theme')));
  const toast = useToast();
  const { busy, run } = useAction();
  useEffect(() => void session.show(dark), [session, dark]);

  const { template, sample, file } = opened;
  const none = !page || page.empty !== null;
  const locked = none || busy;
  const keep = (make: () => Promise<string>) => void run(async () => {
    const name = await make();
    if (name) toast(t('report.saved', { name }));
  });
  const actions = (
    <div className="flex shrink-0 items-center gap-2">
      {page?.large && <StateIcon icon={TriangleAlert} tone="slow" label={t('report.large', { size: formatBytes(page.size) })} />}
      <span className="mr-1 w-max" data-tip={t('report.detail_tip')}><Checkbox label={t('report.detail')} checked={detail} disabled={none} onChange={(on) => session.change({ detail: on })} /></span>
      <Button icon={Pencil} disabled={locked} onClick={() => void run(() => store.edit(template.id))}>{t('report.edit')}</Button>
      <ExportButton disabled={none} busy={busy} onHtml={() => keep(session.save)} onPdf={() => keep(session.print)} />
    </div>
  );
  return (
    <main className={`${PANEL} relative flex-1`} aria-busy={loading || undefined}>
      <PageHeader title={page?.title || template.name} subtitle={sample ? t('report.sample') : file} onBack={sample ? store.toLibrary : () => store.toFile(template)} focusTitle actions={actions} />
      {sample && (
        <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-border bg-info/10 px-4 py-2 text-[13px]">
          <FlaskConical className="size-4 shrink-0 text-info" aria-hidden />
          <span className="min-w-0 flex-1">{t('report.sample_text')}</span>
          <Button size="sm" onClick={() => store.use(template)}>{t('report.sample_use')}</Button>
        </div>
      )}
      {page && <FilterBar page={page} />}
      {failed && <div className="p-4"><LoadFailed message={failed} onRetry={() => void session.show()} /></div>}
      {!page && !failed && <div className="p-5"><Loading /></div>}
      {page?.empty && <NoRows empty={page.empty} onSee={(from, to) => session.change({ period: OWN_DAYS, from, to })} />}
      {page && !page.empty && <div className="min-h-0 flex-1"><ReportFrame html={page.html} title={page.title || template.name} onOnly={(role, value) => session.change({ only: { role, value } })} /></div>}
    </main>
  );
}

/** One button that asks which kind of file to make of the report. */
function ExportButton({ disabled, busy, onHtml, onPdf }: { disabled: boolean; busy: boolean; onHtml: () => void; onPdf: () => void }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  return (
    <>
      <Button ref={trigger} variant="primary" icon={Download} loading={busy} disabled={disabled} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="flex items-center gap-1.5">{t('report.save')}<ChevronDown className="size-3.5 opacity-80" aria-hidden /></span>
      </Button>
      {open && (
        <MenuList
          label={t('report.save')}
          trigger={trigger}
          onClose={close}
          items={[
            { label: t('report.save_pdf'), hint: t('report.save_pdf_hint'), icon: FileText, onSelect: onPdf },
            { label: t('report.save_html'), hint: t('report.save_html_hint'), icon: FileCode, onSelect: onHtml },
          ]}
        />
      )}
    </>
  );
}
