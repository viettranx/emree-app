import { Check, Eye, Undo2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { LoadFailed, Loading } from '../../../components/call-state';
import { Button } from '../../../components/button';
import { IconButton } from '../../../components/icon-button';
import { PageHeader, PANEL } from '../../../layout/page-panel';
import { asTheme, useDark } from '../../../lib/apply-theme';
import { cn, FOCUS } from '../../../lib/class-names';
import { useLeave } from '../../../lib/leave-guard';
import { useSetting } from '../../../lib/settings-context';
import { t } from '../../../lib/translate';
import { useAction } from '../../../lib/use-action';
import { useMediaQuery } from '../../../lib/use-media-query';
import { useUnsavedGuard } from '../../bots/use-unsaved-guard';
import type { Change } from '../report-api';
import { ReportFrame } from '../report-frame';
import { iconOf } from '../report-looks';
import { useReportsStore } from '../reports-context';
import { AssistantBox } from './assistant-box';
import { BlockControls } from './block-controls';
import { BlockList } from './block-list';
import type { DraftStore } from './draft-store';
import { DraftContext, useDraft, useDraftStore } from './editor-context';
import { useUndoKey } from './use-undo-key';

/** Changes a template on real numbers. Nothing is stored before "Lưu mẫu". */
export function DraftEditor({ editing }: { editing: DraftStore }) {
  const { leaveDraft } = useReportsStore();
  useEffect(() => () => leaveDraft(editing), [leaveDraft, editing]);
  return <DraftContext value={editing}><Editor /></DraftContext>;
}

function Editor() {
  const reports = useReportsStore();
  const store = useDraftStore();
  const leave = useLeave();
  const { draft, chosen, page, failed, asking } = useDraft((state) => state);
  const { template, blocks, proposal, changed, canUndo } = draft;
  const dark = useDark(asTheme(useSetting('ui.theme')));
  const wide = useMediaQuery('(min-width: 1180px)');
  const [tab, setTab] = useState<'list' | 'set'>('list');
  const { busy, run } = useAction();
  useEffect(() => void store.show(dark), [store, dark]);

  const locked = busy || asking || proposal !== null;
  const block = blocks.find(({ id }) => id === chosen);
  const choose = (id: string) => {
    if (blocks.some((one) => one.id === id && !one.missing)) store.choose(id);
  };
  const change = (one: Change) => void run(() => store.change(one));
  const undo = () => void run(store.undo);
  useUndoKey(canUndo && !locked, undo);
  const save = () => run(() => reports.keepDraft(store), t('report.kept_template'));
  useUnsavedGuard({ dirty: changed, thing: { icon: iconOf(template.icon), title: template.name, detail: t('report.unsaved') }, problem: '', save: () => run(async () => { await store.keep(); void reports.load(); }, t('report.kept_template')) });

  const actions = (
    <>
      <IconButton icon={Undo2} label={t('flow.undo')} disabled={!canUndo || locked} onClick={undo} />
      <Button variant="ghost" icon={Eye} onClick={() => leave(reports.toReport)}>{t('report.look')}</Button>
      <Button variant="primary" icon={Check} disabled={!changed || locked} onClick={() => void save()}>{t('report.keep_template')}</Button>
    </>
  );
  const list = <BlockList locked={locked} onChoose={choose} onChange={(one) => { change(one); if (one.op === 'add') setTab('set'); }} />;
  const controls = (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto p-3.5">{block && <BlockControls block={block} draft={draft} locked={locked} onChange={change} />}</div>
      <AssistantBox />
    </>
  );
  const side = 'flex min-h-0 shrink-0 flex-col border-border';
  return (
    <main className={`${PANEL} relative flex-1`} aria-busy={busy || undefined}>
      <PageHeader title={template.name} subtitle={changed ? t('report.unsaved') : template.baseName ? t('report.from', { name: template.baseName }) : undefined} onBack={() => leave(reports.toLibrary)} focusTitle actions={actions} />
      <div className="flex min-h-0 flex-1">
        <aside aria-label={t('report.parts')} className={cn(side, 'border-r', wide ? 'w-[292px]' : 'w-[312px]')}>
          {wide ? (
            <><h2 className="shrink-0 px-4 pb-1.5 pt-3.5 text-[14px] font-semibold">{t('report.parts')}</h2><div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">{list}</div></>
          ) : (
            <>
              <div className="shrink-0 p-2.5"><div role="tablist" aria-label={t('report.edit')} className="flex gap-1 rounded-xl border border-border bg-surface-primary/60 p-1">
                {(['list', 'set'] as const).map((one) => <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)} className={cn('h-8 flex-1 cursor-pointer rounded-lg text-[13px] font-medium text-text-secondary aria-selected:bg-accent-fill aria-selected:text-on-accent', FOCUS)}>{t(one === 'list' ? 'report.tab_parts' : 'report.tab_set')}</button>)}
              </div></div>
              {tab === 'list' ? <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">{list}</div> : controls}
            </>
          )}
        </aside>
        <div className="relative min-w-0 flex-1">
          {failed ? <div className="p-4"><LoadFailed message={failed} onRetry={store.again} /></div> : page ? <ReportFrame html={page.html} title={t('report.editing_page')} chosen={chosen} onBlock={(id) => { choose(id); setTab('set'); }} /> : <div className="p-5"><Loading /></div>}
          {proposal && <div role="status" className="pointer-events-none absolute inset-x-0 top-3 flex justify-center"><span className="flex items-center gap-2 rounded-xl border border-accent/50 bg-surface-popover px-3.5 py-2 text-[13px] shadow-[var(--shadow-2)]"><Eye className="size-3.5 text-accent" aria-hidden /><span><b className="font-semibold">{t('report.seeing_draft')}</b> · {t('report.not_yet')}</span></span></div>}
        </div>
        {wide && <aside aria-label={t('report.tab_set')} className={cn(side, 'w-[320px] border-l')}>{controls}</aside>}
      </div>
    </main>
  );
}
