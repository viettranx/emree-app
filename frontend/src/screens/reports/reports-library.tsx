import { FileInput, LayoutTemplate } from 'lucide-react';
import { useEffect } from 'react';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Empty } from '../../components/empty';
import { Segmented } from '../../components/segmented';
import { useToast } from '../../components/toast';
import { PagePanel } from '../../layout/page-panel';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import type { Card } from './report-api';
import { ReportCard } from './report-card';
import { useReports, useReportsStore } from './reports-context';

const TABS = [{ value: 'ready', label: t('report.tab_ready') }, { value: 'mine', label: t('report.tab_mine') }] as const;

/** All templates: the ones of the app by area, and the person's own. */
export function ReportsLibrary() {
  const store = useReportsStore();
  const library = useReports((state) => state.library);
  const tab = useReports((state) => state.tab);
  const toast = useToast();
  const { busy, run } = useAction();
  useEffect(() => void store.load(), [store]);
  const bring = () => void run(async () => {
    if (await store.import()) toast(t('report.imported'));
  });
  const importing = <Button icon={FileInput} loading={busy} onClick={bring}>{t('report.import')}</Button>;
  return (
    <PagePanel title={t('nav.reports')} subtitle={t('report.subtitle')} actions={<div className="flex items-center gap-2"><Segmented label={t('report.tabs')} options={TABS} value={tab} onChange={store.showTab} />{importing}</div>}>
      {library.status === 'loading' && <Loading />}
      {library.status === 'failed' && <LoadFailed message={library.message} onRetry={() => void store.load()} />}
      {library.status === 'ready' && tab === 'mine' && (library.data.mine.length > 0
        ? <Cards label={t('report.tab_mine')} cards={library.data.mine} />
        : <Empty icon={LayoutTemplate} title={t('report.none')} text={t('report.none_text')} action={<><Button variant="primary" onClick={() => store.showTab('ready')}>{t('report.choose_ready')}</Button>{importing}</>} />)}
      {library.status === 'ready' && tab === 'ready' && (
        <div className="flex flex-col gap-7">
          {library.data.areas.map(({ id, name, templates }) => (
            <section key={id} aria-labelledby={`area-${id}`} className="flex flex-col gap-3">
              <h2 id={`area-${id}`} className="text-[15px] font-semibold text-text-secondary">{name}</h2>
              <Cards label={name} cards={templates} />
            </section>
          ))}
        </div>
      )}
    </PagePanel>
  );
}

const Cards = ({ label, cards }: { label: string; cards: Card[] }) => <ul aria-label={label} className="grid grid-cols-2 gap-4 min-[1180px]:grid-cols-3">{cards.map((card) => <ReportCard key={card.id} card={card} />)}</ul>;
