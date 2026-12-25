import { BookOpen, FolderPlus, MessageSquare, Pencil, Plus, Search, Trash2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { Hit, Set as KnowledgeSet, Source } from '../../api/localai/internal/knowledge';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { useConfirm } from '../../components/confirm-dialog';
import { Empty } from '../../components/empty';
import { FileBadge } from '../../components/file-badge';
import { Menu } from '../../components/menu';
import { PagePanel } from '../../layout/page-panel';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { AskBox } from './ask-box';
import { changedDay } from './changed-day';
import { DocumentList } from './document-list';
import { ExchangeCard } from './exchange-card';
import { useKnowledge, useKnowledgeStore } from './knowledge-context';
import { isRunning, type Exchange } from './knowledge-store';
import { PieceDialog } from './piece-dialog';
import { SearchView } from './search-view';
import { SetDialog } from './set-dialog';
import { useAddDocuments } from './use-add-documents';

const NONE: Exchange[] = [];

/** One set: questions on top, the documents they are answered from below. */
export function SetPage({ set, onBack }: { set: KnowledgeSet; onBack: () => void }) {
  const { id, name, about, updated_at } = set;
  const store = useKnowledgeStore();
  const sources = useKnowledge((state) => state.sources[id]);
  const exchanges = useKnowledge((state) => state.exchanges[id] ?? NONE);
  const adding = useKnowledge((state) => state.adding[id]);
  const [question, setQuestion] = useState('');
  const [mode, setMode] = useState<'start' | 'search' | 'back'>('start'); // back: what had the focus is gone, so the keyboard goes on in the question
  const [shown, setShown] = useState<{ hit: Hit; search?: string } | null>(null);
  const [renaming, setRenaming] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const confirm = useConfirm();
  const { run } = useAction();
  const add = useAddDocuments(id);
  useEffect(() => void store.loadSources(id), [store, id]);

  const documents = sources?.status === 'ready' ? sources.data : [];
  const count = sources?.status === 'ready' ? documents.length : set.sources;
  const canAsk = documents.some(({ error }) => !error);
  const searching = mode === 'search' && canAsk;
  const running = exchanges.some(isRunning);
  const free = adding === undefined;

  /** The button that was pressed changes or goes away. */
  const thenType = (action: () => void) => () => {
    action();
    field.current?.focus();
  };
  const drop = async (source: Source) => {
    const yes = await confirm({
      title: t('knowledge.drop_title'),
      text: t('knowledge.drop_text'),
      thing: { icon: <FileBadge name={source.name} />, title: source.name, detail: formatBytes(source.size) },
      confirmLabel: t('knowledge.drop_ok'),
      danger: true,
    });
    if (yes && (await run(() => store.drop(id, source.id), t('knowledge.dropped_out')))) addButton.current?.focus();
  };
  const remove = async () => {
    const yes = await confirm({ title: t('knowledge.delete_title'), text: t('knowledge.delete_text'), thing: { icon: BookOpen, title: name, detail: t('knowledge.count', { n: String(count) }) }, confirmLabel: t('knowledge.delete'), danger: true });
    if (yes && (await run(() => store.remove(id), t('knowledge.deleted')))) onBack();
  };

  const actions = (
    <>
      {canAsk && <Button size="sm" icon={searching ? MessageSquare : Search} onClick={() => setMode(searching ? 'back' : 'search')}>{t(searching ? 'knowledge.to_ask' : 'knowledge.to_search')}</Button>}
      <Menu
        label={t('common.more', { name })}
        items={[
          { label: t('knowledge.rename'), icon: Pencil, onSelect: () => setRenaming(true) },
          { label: t('knowledge.delete'), icon: Trash2, onSelect: () => void remove(), separated: true },
        ]}
      />
    </>
  );
  return (
    <PagePanel focusTitle title={name} subtitle={t('knowledge.set_line', { n: String(count), day: changedDay(updated_at) })} onBack={searching ? () => setMode('back') : onBack} actions={actions}>
      <div className="mx-auto flex w-full max-w-[720px] flex-col gap-4">
        {searching ? <SearchView set={id} onShow={(hit, search) => setShown({ hit, search })} onClose={() => setMode('back')} /> : (
          <>
            {canAsk && (
              <AskBox
                field={field}
                autoFocus={mode === 'back'}
                value={question}
                onChange={setQuestion}
                running={running}
                onAsk={(text) => thenType(() => { setQuestion(''); void store.ask(id, text); })()}
                onStop={thenType(() => store.stop(id))}
              />
            )}
            {exchanges.length > 0 && (
              <section aria-label={t('knowledge.answers')} aria-live="polite" className="flex flex-col gap-3">
                {exchanges.map((exchange) => (
                  <ExchangeCard key={exchange.id} exchange={exchange} onShow={(hit) => setShown({ hit })} onAgain={running ? undefined : thenType(() => store.again(id, exchange))} onAdd={free ? () => void add() : undefined} />
                ))}
              </section>
            )}
            {(!sources || sources.status === 'loading') && <Loading />}
            {sources?.status === 'failed' && <LoadFailed message={sources.message} onRetry={() => void store.loadSources(id)} />}
            {sources?.status === 'ready' && (documents.length === 0 && !adding ? (
              <Empty icon={FolderPlus} title={t('knowledge.empty')} text={t('knowledge.empty_text')} action={<Button ref={addButton} variant="primary" icon={Plus} loading={!free} onClick={() => { setMode('back'); void add(); }}>{t('knowledge.add')}</Button>} />
            ) : (
              <DocumentList sources={documents} adding={adding} addButton={addButton} onAdd={() => void add()} onDrop={(source) => void drop(source)} />
            ))}
          </>
        )}
      </div>
      {shown && <PieceDialog {...shown} onClose={() => setShown(null)} />}
      {renaming && <SetDialog title={t('knowledge.rename_title')} confirm={t('knowledge.rename_ok')} start={{ name, about }} onClose={() => setRenaming(false)} onDone={(to, why) => store.rename(id, to, why)} />}
    </PagePanel>
  );
}
