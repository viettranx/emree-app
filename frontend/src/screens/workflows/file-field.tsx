import { FolderOpen, X } from 'lucide-react';
import { useCallback, useState, type ReactNode } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { FileRef } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { FileThumb } from '../../components/file-thumb';
import { IconButton } from '../../components/icon-button';
import { Pill } from '../../components/pill';
import { ProgressBar } from '../../components/progress-bar';
import { cn } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useAppEvent, type WorkflowCopying } from '../../lib/use-app-event';
import { filesIn, type FormField } from './form-values';

type Props = { workflow: string; field: FormField & { control: 'files' }; value: unknown; error?: string; onChange: (value: FileRef | FileRef[] | undefined) => void; /** What the chosen files still need. */ children?: ReactNode };

/** The files for one node. Go opens the dialog and keeps a copy, so nothing here knows a path. */
export function FileField({ workflow, field: { node, name, hint, required, endings, many, max_size }, value, error, onChange, children }: Props) {
  const { busy, run } = useAction();
  const files = filesIn(value);
  const [copying, setCopying] = useState<WorkflowCopying | null>(null);
  useAppEvent('workflow.copying', useCallback((event: WorkflowCopying) => { if (event.workflow === workflow && event.node === node) setCopying(event); }, [workflow, node]));
  const pick = () => {
    setCopying(null);
    void run(async () => {
      const picked = await unwrap(WorkflowService.PickFiles(workflow, node), []);
      if (picked.length === 0) return; // cancelled
      const [first] = picked;
      if (!many) forget(files);
      onChange(many ? [...files, ...picked] : first);
    });
  };
  // Go also forgets what no run needs by itself, so nobody has to hear when this fails.
  const forget = (gone: FileRef[]) => gone.forEach(({ id }) => void unwrap(WorkflowService.ForgetFile(id), false).catch(() => {}));
  const drop = (file: FileRef) => {
    forget([file]);
    const left = files.filter(({ id }) => id !== file.id);
    onChange(many ? left : undefined);
  };
  const kinds = [...new Set(endings.map((ending) => ending.replace('.', '').toUpperCase()))];
  const about = [kinds.slice(0, 6).join(', ') + (kinds.length > 6 ? '…' : ''), t('flow.up_to', { size: formatBytes(max_size) })].filter(Boolean).join(' · ');
  return (
    <Card title={required ? name : t('flow.not_required', { name })}>
      {hint && <p className="-mt-1.5 mb-2.5 text-caption text-text-muted">{hint}</p>}
      <div className="flex flex-col gap-2">
        {files.map((file) => (
          <div key={file.id} className="flex min-w-0 items-center gap-3 rounded-xl border border-border px-3 py-2.5">
            <FileThumb file={file} />
            <b className="min-w-0 font-semibold [overflow-wrap:anywhere]">{file.name}</b>
            <span className="flex-1"><Pill>{formatBytes(file.size)}</Pill></span>
            <IconButton size="sm" icon={X} label={t('flow.drop_file', { name: file.name })} disabled={busy} onClick={() => drop(file)} />
          </div>
        ))}
        {(files.length === 0 || many) && (
          <div className={cn('flex flex-wrap items-center gap-3 rounded-xl border-[1.5px] border-dashed px-4', files.length ? 'py-2.5' : 'py-5', error ? 'border-error' : 'border-text-muted/60')}>
            <Button icon={FolderOpen} loading={busy} onClick={pick}>{t(many ? 'flow.pick_files' : 'flow.pick_file')}</Button>
            <span className="min-w-0 text-caption text-text-muted" title={kinds.join(', ')}>{about}</span>
          </div>
        )}
        {busy && copying && (
          <div className="flex flex-col gap-1.5">
            <p className="flex items-baseline gap-2 text-caption text-text-secondary">
              <span className="min-w-0 flex-1 truncate" title={copying.name}>{t('flow.copying', { name: copying.name })}</span>
              {copying.files > 1 && <span className="shrink-0 tabular-nums">{copying.file}/{copying.files}</span>}
              <span className="shrink-0 tabular-nums">{formatBytes(copying.done)}/{formatBytes(copying.size)}</span>
            </p>
            <ProgressBar label={t('flow.copying', { name: copying.name })} percent={copying.size ? Math.min(100, Math.round((copying.done / copying.size) * 100)) : null} />
          </div>
        )}
        {children}
        {error && <p role="alert" className="text-caption text-error">{error}</p>}
      </div>
    </Card>
  );
}
