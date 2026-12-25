import { BookOpen } from 'lucide-react';
import { useState } from 'react';
import { TranslateService } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { ListRow } from '../../components/list-row';
import { Segmented } from '../../components/segmented';
import { PagePanel } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import { DocumentTab } from './document-tab';
import { LanguageBar } from './language-bar';
import { ReadAgain } from './read-again';
import { TermsDialog } from './terms-dialog';
import { TextTab } from './text-tab';
import { useChoices, type Tab } from './translate-context';

const TABS = [
  { value: 'text', label: t('translate.tab_text') },
  { value: 'document', label: t('translate.tab_document') },
] as const;

export function TranslateScreen({ tab, onTab }: { tab: Tab; onTab: (tab: Tab) => void }) {
  return (
    <PagePanel title={t('nav.translate')} actions={<Segmented label={t('translate.tabs')} options={TABS} value={tab} onChange={onTab} />}>
      <Card><LanguageBar /></Card>
      {tab === 'text' ? <TextTab /> : <DocumentTab />}
      <Terms />
      {tab === 'text' && <ReadAgain />}
    </PagePanel>
  );
}

const listTerms = () => unwrap(TranslateService.ListTerms(), []);

function Terms() {
  const { state, reload } = useCall(listTerms);
  const { target } = useChoices().languages;
  const [open, setOpen] = useState(false);
  if (state.status === 'loading') return null;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={() => void reload()} />;
  const terms = state.data;
  return (
    <>
      <ListRow framed icon={BookOpen} tone="accent" title={t('terms.title')} detail={terms.length ? t('terms.count', { n: String(terms.length) }) : t('terms.none')}>
        <Button size="sm" onClick={() => setOpen(true)}>{t(terms.length ? 'terms.change' : 'terms.add')}</Button>
      </ListRow>
      {open && <TermsDialog terms={terms} target={target} onChanged={reload} onClose={() => setOpen(false)} />}
    </>
  );
}
