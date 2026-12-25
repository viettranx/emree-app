import { FileUp, FileX, FolderOpen, Languages as LanguagesIcon, X } from 'lucide-react';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Card } from '../../components/card';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { Pill } from '../../components/pill';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { DocumentRow } from './document-row';
import { useChoices, useDocuments, useDocumentStore } from './translate-context';

export function DocumentTab() {
  const refused = useDocuments((state) => state.refused);
  return (
    <>
      <PickArea />
      {refused && <Note tone="err" icon={FileX}>{refused}</Note>}
      <DocumentList />
    </>
  );
}

/** Looks like a place to drop a file, but only offers the button: dropping does not work yet. */
function PickArea() {
  const store = useDocumentStore();
  const picked = useDocuments((state) => state.picked);
  const { languages } = useChoices();
  const { busy, run } = useAction();
  if (!picked) {
    return (
      <div className="flex flex-col items-center gap-2 rounded-[var(--radius-panel)] border-[1.5px] border-dashed border-text-muted/60 bg-surface-primary px-5 py-7 text-center">
        <FileUp className="size-7 text-accent" aria-hidden />
        <b className="font-semibold">{t('document.pick_title')}</b>
        <span className="text-caption text-text-muted">{t('document.pick_text')}</span>
        <Button icon={FolderOpen} loading={busy} onClick={() => void run(store.pick)}>{t('document.pick')}</Button>
      </div>
    );
  }
  return (
    <div className="flex min-w-0 items-center gap-3 rounded-xl border border-border bg-surface-primary px-3 py-2.5">
      <FileBadge name={picked.name} />
      <b className="min-w-0 font-semibold [overflow-wrap:anywhere]">{picked.name}</b>
      <span className="flex-1"><Pill>{formatBytes(picked.size)}</Pill></span>
      <IconButton icon={X} label={t('document.unpick')} disabled={busy} onClick={store.unpick} />
      <Button variant="primary" icon={LanguagesIcon} loading={busy} onClick={() => void run(() => store.start(languages))}>{t('translate.start')}</Button>
    </div>
  );
}

function DocumentList() {
  const store = useDocumentStore();
  const list = useDocuments((state) => state.list);
  if (list.status === 'loading') return <Loading />;
  if (list.status === 'failed') return <LoadFailed message={list.message} onRetry={() => void store.load()} />;
  if (list.data.length === 0) return null;
  return (
    <Card title={t('document.list')}>
      <ul>{list.data.map((item) => <DocumentRow key={item.id} item={item} />)}</ul>
    </Card>
  );
}
