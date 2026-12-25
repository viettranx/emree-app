import { BookOpen, FileText, LibraryBig, Plus } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { Set as KnowledgeSet } from '../../api/localai/internal/knowledge';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Empty } from '../../components/empty';
import { Pill } from '../../components/pill';
import { useToast } from '../../components/toast';
import { PagePanel } from '../../layout/page-panel';
import { cn, FOCUS } from '../../lib/class-names';
import { formatMoment } from '../../lib/format';
import { t } from '../../lib/translate';
import { LOOKS } from '../start/jobs';
import { changedDay } from './changed-day';
import { useKnowledge, useKnowledgeStore } from './knowledge-context';
import { SetDialog } from './set-dialog';

export function KnowledgeList({ onOpen }: { onOpen: (set: string) => void }) {
  const store = useKnowledgeStore();
  const list = useKnowledge((state) => state.list);
  const [creating, setCreating] = useState(false);
  const toast = useToast();
  /** The new set is opened. It is empty, so the person is told that it was made. */
  const create = async (name: string, about: string) => {
    onOpen(await store.create(name, about));
    toast(t('knowledge.created', { name }));
  };
  useEffect(() => void store.load(), [store]);
  const none = list.status === 'ready' && list.data.length === 0;
  return (
    <PagePanel
      focusTitle
      title={t('nav.knowledge')}
      subtitle={t('knowledge.subtitle')}
      actions={list.status === 'ready' && !none && <Button size="sm" variant="primary" icon={Plus} onClick={() => setCreating(true)}>{t('knowledge.create')}</Button>}
    >
      {list.status === 'loading' && <Loading />}
      {list.status === 'failed' && <LoadFailed message={list.message} onRetry={() => void store.load()} />}
      {none && <Empty icon={LibraryBig} title={t('knowledge.none')} text={t('knowledge.none_text')} action={<Button variant="primary" icon={Plus} onClick={() => setCreating(true)}>{t('knowledge.create_first')}</Button>} />}
      {list.status === 'ready' && !none && (
        <ul aria-label={t('nav.knowledge')} className="grid grid-cols-2 gap-3 min-[1180px]:grid-cols-3">
          {list.data.map((set) => <li key={set.id} className="flex min-w-0"><SetCard set={set} onOpen={() => onOpen(set.id)} /></li>)}
        </ul>
      )}
      {creating && <SetDialog title={t('knowledge.create_title')} confirm={t('knowledge.create_ok')} onClose={() => setCreating(false)} onDone={create} />}
    </PagePanel>
  );
}

const TILES = [LOOKS.audio.tile, LOOKS.doc.tile, LOOKS.fashion.tile, LOOKS.image.tile];
/** From the id, so that a set keeps its colour when the order changes. */
const tileOf = (id: string) => TILES[[...id].reduce((sum, letter) => sum + letter.charCodeAt(0), 0) % TILES.length];

const MOST = 130;
/** A card has room for the beginning; the rest is in its tooltip. */
const opening = (about: string) => (about.length > MOST ? `${about.slice(0, about.lastIndexOf(' ', MOST) + 1 || MOST).trimEnd()}…` : about);

function SetCard({ set: { id, name, about, sources, updated_at }, onOpen }: { set: KnowledgeSet; onOpen: () => void }) {
  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn('flex w-full min-w-0 cursor-pointer flex-col rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 text-left shadow-[var(--shadow-1)] transition-[border-color,box-shadow] duration-150 [overflow-wrap:anywhere] hover:border-text-muted hover:shadow-[var(--shadow-2)] dark:bg-surface-secondary', FOCUS)}
    >
      <span className={cn('mb-3 grid size-11 place-items-center rounded-xl', tileOf(id))}><BookOpen className="size-5" aria-hidden /></span>
      <b className="text-[15.5px] font-semibold leading-snug">{name}</b>
      {about && <span className="mt-1 text-[13px] leading-5 text-text-secondary" title={about}>{opening(about)}</span>}
      <span className="mt-auto flex w-full flex-wrap items-center justify-between gap-2 pt-4 text-caption text-text-muted">
        <Pill icon={FileText}>{t('knowledge.count', { n: String(sources) })}</Pill>
        <span title={t('knowledge.changed_at', { time: formatMoment(updated_at) })}>{changedDay(updated_at)}</span>
      </span>
    </button>
  );
}
