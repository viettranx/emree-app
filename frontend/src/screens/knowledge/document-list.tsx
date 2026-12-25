import { Check, ExternalLink, FileText, Plus, TriangleAlert, X } from 'lucide-react';
import type { Ref } from 'react';
import { KnowledgeService } from '../../api/localai/internal/api';
import type { Source } from '../../api/localai/internal/knowledge';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { ListRow } from '../../components/list-row';
import { ProgressBar } from '../../components/progress-bar';
import { Spinner } from '../../components/spinner';
import { StateIcon } from '../../components/state-icon';
import { unwrap } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import type { KnowledgeAdding } from '../../lib/use-app-event';
import { PictureReader } from '../models/picture-reader';

type Props = {
  sources: Source[];
  /** Null while the person chooses files, undefined when nothing is being added. */
  adding: KnowledgeAdding | null | undefined;
  addButton: Ref<HTMLButtonElement>;
  onAdd: () => void;
  onDrop: (source: Source) => void;
};

export function DocumentList({ sources, adding, addButton, onAdd, onDrop }: Props) {
  return (
    <section aria-label={t('knowledge.documents')} className="flex flex-col gap-2.5">
      <div className="flex items-center gap-2">
        <FileText className="size-4 shrink-0 text-text-secondary" aria-hidden />
        <h2 className="flex-1 text-[15px] font-semibold">{t('knowledge.documents')}</h2>
        <Button ref={addButton} size="sm" icon={Plus} loading={adding !== undefined} onClick={onAdd}>{t('knowledge.add')}</Button>
      </div>
      {adding && <Reading adding={adding} />}
      {sources.some(({ error }) => error === 'file_scanned') && <PictureReader title={t('reader.needed_scan')} />}
      {sources.length > 0 && <Card>{sources.map((source) => <DocumentRow key={source.id} source={source} onDrop={() => onDrop(source)} />)}</Card>}
      <p className="text-caption text-text-muted">{t('knowledge.only_read')}</p>
    </section>
  );
}

function Reading({ adding: { name, file, files } }: { adding: KnowledgeAdding }) {
  return (
    <Card>
      <div role="status" className="mb-2.5 flex items-center gap-2.5 text-[13px] leading-5">
        <Spinner />
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{t('knowledge.reading', { name })}</span>
        {files > 1 && <span className="shrink-0 tabular-nums text-text-secondary">{file}/{files}</span>}
      </div>
      <ProgressBar label={t('knowledge.reading', { name })} percent={files > 1 ? Math.round(((file - 1) / files) * 100) : null} />
      <p className="mt-2.5 text-caption text-text-muted">{t('knowledge.reading_text')}</p>
    </Card>
  );
}

function DocumentRow({ source: { id, name, size, error, reason_vi }, onDrop }: { source: Source; onDrop: () => void }) {
  const { busy, run } = useAction();
  return (
    <ListRow icon={<FileBadge name={name} />} tone="muted" title={name} detail={error ? reason_vi || t('knowledge.unread') : formatBytes(size)}>
      <StateIcon icon={error ? TriangleAlert : Check} tone={error ? 'bad' : 'ready'} label={t(error ? 'knowledge.unread' : 'knowledge.read')} />
      <IconButton size="sm" icon={ExternalLink} label={t('knowledge.open_name', { name })} data-tip={t('knowledge.open')} disabled={busy} onClick={() => void run(async () => void (await unwrap(KnowledgeService.Open(id), false)))} />
      <IconButton size="sm" icon={X} label={t('knowledge.drop_name', { name })} data-tip={t('knowledge.drop')} onClick={onDrop} />
    </ListRow>
  );
}
