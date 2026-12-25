import { Eye } from 'lucide-react';
import type { FileRef, RunView } from '../../api/localai/internal/flow';
import { Card } from '../../components/card';
import { FileThumb, isPicture } from '../../components/file-thumb';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { filesIn } from './form-values';
import { isRecord, kindOfNode, readWire, type Graph } from './graph';
import { hasOutput } from './run-look';

/** The chosen files that go into each node that reads documents. */
function readersOf(graph: Graph, view: RunView): { node: string; files: FileRef[] }[] {
  const form: unknown = view.options?.form;
  return graph.nodes.filter(({ type }) => kindOfNode(type) === 'doc.read').map(({ id }) => {
    const from = graph.edges.map(readWire).find((wire) => wire.to === id && wire.in === 'f')?.from ?? '';
    return { node: id, files: isRecord(form) ? filesIn(form[from]) : [] };
  });
}

/** The photo that is being read, and afterwards a word of care about what came out of photos. */
export function ReadingCard({ graph, view }: { graph: Graph; view: RunView }) {
  const readers = readersOf(graph, view);
  for (const { node, files } of readers) {
    const state = view.nodes.find((one) => one.node === node);
    const file = files[(state?.done ?? 0) + (state?.failed ?? 0)];
    if (state?.state !== 'running' || !file || !isPicture(file.name)) continue;
    return (
      <Card title={t('reader.now')}>
        <div className="flex items-center gap-4">
          <div className="relative grid h-40 w-32 shrink-0 place-items-center overflow-hidden rounded-lg border border-border">
            <FileThumb key={file.id} file={file} large />
            <i className="absolute inset-x-0 top-0 h-1/3 animate-scan bg-gradient-to-b from-transparent via-accent/45 to-transparent" aria-hidden />
          </div>
          <div className="min-w-0 flex-1 text-[13px]">
            <b className="block text-[14px] font-semibold [overflow-wrap:anywhere]">{file.name}</b>
            <p className="mt-1 text-text-secondary">{t('reader.now_text')}</p>
          </div>
        </div>
      </Card>
    );
  }
  const photos = readers.filter(({ node }) => hasOutput(view.nodes.find((one) => one.node === node)?.state)).flatMap(({ files }) => files.filter(({ name }) => isPicture(name))).length;
  if (view.state !== 'done' || photos === 0) return null;
  return <Note tone="warn" icon={Eye} title={t('reader.read', { n: String(photos) })}>{t('reader.check')}</Note>;
}
