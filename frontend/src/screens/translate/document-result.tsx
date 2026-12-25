import { ExternalLink, FolderDown, Info, TriangleAlert, Type } from 'lucide-react';
import { useCallback } from 'react';
import { TranslateService } from '../../api/localai/internal/api';
import { Result, type Artifact } from '../../api/localai/internal/workflows/translate';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { FileBadge } from '../../components/file-badge';
import { Note } from '../../components/note';
import { useToast } from '../../components/toast';
import { unwrap } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { t, type TextKey } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useCall } from '../../lib/use-call';
import { IssueList } from './issue-list';
import { tellNotes } from './problem-text';
import { ReadAgain } from './read-again';

/** What came out of a finished document: its files first, then what the person should look at. */
export function DocumentResult({ run }: { run: string }) {
  const { state, reload } = useCall(useCallback(() => unwrap(TranslateService.GetDocument(run), new Result()), [run]));
  return (
    <div className="mt-3 flex flex-col gap-2.5">
      {state.status === 'loading' && <Loading />}
      {state.status === 'failed' && <LoadFailed message={state.message} onRetry={() => void reload()} />}
      {state.status === 'ready' && <Content result={state.data} />}
    </div>
  );
}

function Content({ result: { artifacts, failed, plain, notes, simple } }: { result: Result }) {
  const left = tellNotes(notes ?? []);
  return (
    <>
      {(artifacts ?? []).map((artifact) => <File key={artifact.id} artifact={artifact} />)}
      <ReadAgain />
      {simple && <Note tone="muted" icon={Info}>{t('document.simple')}</Note>}
      <IssueList tone="warn" icon={TriangleAlert} title={t('issue.failed_title', { n: String(failed?.length ?? 0) })} text={t('issue.failed_text')} issues={failed ?? []} reasons />
      <IssueList tone="muted" icon={Type} title={t('issue.plain_title', { n: String(plain?.length ?? 0) })} text={t('issue.plain_text')} issues={plain ?? []} />
      {left.length > 0 && <Note tone="muted" icon={Info}>{left.map((text) => <p key={text} className="mt-1 first:mt-0">{text}</p>)}</Note>}
    </>
  );
}

const KINDS: Record<string, TextKey> = { translated: 'document.kind_translated', bilingual: 'document.kind_bilingual', simple: 'document.kind_simple' };

function File({ artifact: { id, kind, path, size } }: { artifact: Artifact }) {
  const toast = useToast();
  const { busy, run } = useAction();
  const name = path.slice(path.lastIndexOf('/') + 1);
  const known = KINDS[kind];
  const open = () => run(async () => void (await unwrap(TranslateService.OpenResult(id), false)));
  const save = () =>
    run(async () => {
      const saved = await unwrap(TranslateService.SaveResult(id), '');
      if (saved) toast(t('document.saved', { name: saved }));
    });
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border border-border bg-surface-primary px-3 py-2.5">
      <FileBadge name={name} />
      <div className="min-w-48 flex-1">
        <b className="block font-semibold">{known ? t(known) : name}</b>
        <span className="block text-caption text-text-muted [overflow-wrap:anywhere]">{name} · {formatBytes(size)}</span>
      </div>
      <div className="flex shrink-0 gap-2">
        <Button size="sm" variant="primary" icon={ExternalLink} disabled={busy} onClick={() => void open()}>{t('document.open')}</Button>
        <Button size="sm" icon={FolderDown} disabled={busy} onClick={() => void save()}>{t('document.save')}</Button>
      </div>
    </div>
  );
}
