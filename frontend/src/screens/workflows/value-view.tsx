import { Check, Copy, Download, Minus, X } from 'lucide-react';
import { useState } from 'react';
import { WorkflowService } from '../../api/localai/internal/api';
import type { Value } from '../../api/localai/internal/flow';
import { Button } from '../../components/button';
import { FileBadge } from '../../components/file-badge';
import { Pill } from '../../components/pill';
import { useToast } from '../../components/toast';
import { unwrap } from '../../lib/call';
import { useCopyText } from '../../lib/copy-text';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { Markdown } from '../chat/markdown';
import { RecordView } from './record-view';
import { ScriptView } from './script-view';
import { TableView } from './table-view';
import { PictureTile } from './picture-tile';
import { filesOf, isEmptyValue, onlyPictures, tellCell } from './value-parts';

/** Where a value comes from, so that its files can be saved. */
export type Place = { run: string; node: string; port: string };
type Props = { value: Value; place?: Place; item?: number };

/** Enough to read; the rest is copied or saved. */
const MOST_LETTERS = 60_000;
const FEW = 20;

/** Shows what a node gave, by its kind. Nothing here is taken for HTML and nothing is fetched. */
export function ValueView({ value, place, item = -1 }: Props) {
  if (value.gap) return <Nothing>{t('flow.gap')}</Nothing>;
  if (isEmptyValue(value)) return <Nothing>{t('flow.empty_value')}</Nothing>;
  if (value.list) return <ListView items={value.items ?? []} place={place} />;
  switch (value.kind) {
    case 'text':
      return <TextView text={String(value.data)} />;
    case 'table':
      return <TableView data={value.data} />;
    case 'transcript':
      return <ScriptView data={value.data} />;
    case 'image':
    case 'video':
      return <PictureView value={value} place={place} item={item} />;
    case 'file':
      return <FileView value={value} place={place} item={item} />;
    case 'bool':
      return <Pill icon={value.data === true ? Check : X}>{t(value.data === true ? 'flow.yes' : 'flow.no')}</Pill>;
    case 'number':
      return <b className="text-[15px] font-semibold tabular-nums">{tellCell(value.data)}</b>;
    default:
      return <RecordView data={value.data} />;
  }
}

const Nothing = ({ children }: { children: string }) => <p className="flex items-center gap-1.5 text-[13px] text-text-muted"><Minus className="size-3.5 shrink-0" aria-hidden />{children}</p>;

function TextView({ text }: { text: string }) {
  const copy = useCopyText();
  return (
    <div>
      <div className="[overflow-wrap:anywhere]"><Markdown text={text.slice(0, MOST_LETTERS)} /></div>
      {text.length > MOST_LETTERS && <p className="mt-2 text-caption text-text-muted">{t('flow.cut_text')}</p>}
      <Button className="mt-2.5" size="sm" icon={Copy} onClick={() => void copy(text)}>{t('flow.copy_text')}</Button>
    </div>
  );
}

function ListView({ items, place }: { items: Value[]; place?: Place }) {
  const [most, setMost] = useState(FEW);
  const save = useSave(place, -1);
  const files = items.flatMap(filesOf).length;
  return (
    <div>
      {place && files > 1 && <Button className="mb-2.5" size="sm" icon={Download} loading={save.busy} onClick={save.start}>{t('flow.save_all', { n: String(files) })}</Button>}
      <ol className={onlyPictures(items) ? 'grid grid-cols-3 gap-3.5' : 'flex flex-col gap-3'}>
        {items.slice(0, most).map((one, i) => (
          <li key={i} className={isFile(one) ? 'min-w-0' : 'border-t border-border pt-3 first:border-t-0 first:pt-0'}>
            {!isFile(one) && <span className="mb-1 block text-caption font-medium text-text-muted">{t('flow.nth', { n: String(i + 1) })}</span>}
            <ValueView value={one} place={place} item={i} />
          </li>
        ))}
      </ol>
      {items.length > most && <Button className="mt-3" size="sm" variant="ghost" onClick={() => setMost(most + 50)}>{t('flow.see_more', { n: String(items.length - most) })}</Button>}
    </div>
  );
}

const isFile = (value: Value) => filesOf(value).length > 0;

function PictureView({ value, place, item }: { value: Value; place?: Place; item: number }) {
  const save = useSave(place, item);
  const [file] = filesOf(value);
  if (!file) return <Nothing>{t('flow.empty_value')}</Nothing>;
  return (
    <div className="max-w-80">
      <PictureTile file={file} clip={value.kind === 'video'} />
      <div className="mt-1.5 flex min-h-8 items-center gap-2">
        <b className="min-w-0 flex-1 truncate text-[13px] font-medium" title={file.name}>{file.name}</b>
        {place && <Button size="sm" icon={Download} aria-label={t('flow.save_name', { name: file.name })} loading={save.busy} onClick={save.start}>{t('flow.save')}</Button>}
      </div>
    </div>
  );
}

function FileView({ value, place, item }: { value: Value; place?: Place; item: number }) {
  const save = useSave(place, item);
  const [file] = filesOf(value);
  if (!file) return <Nothing>{t('flow.empty_value')}</Nothing>;
  return (
    <div className="flex min-w-0 items-center gap-3 rounded-xl border border-border px-3 py-2.5">
      <FileBadge name={file.name} />
      <div className="min-w-0 flex-1">
        <b className="block font-semibold [overflow-wrap:anywhere]">{file.name}</b>
        <span className="block text-caption text-text-muted">{formatBytes(file.size)}</span>
      </div>
      {place && <Button size="sm" icon={Download} aria-label={t('flow.save_name', { name: file.name })} loading={save.busy} onClick={save.start}>{t('flow.save')}</Button>}
    </div>
  );
}

/** Go asks where to and writes the files. An empty answer means that the person changed their mind. */
function useSave(place: Place | undefined, item: number) {
  const toast = useToast();
  const { busy, run } = useAction();
  const start = () =>
    void run(async () => {
      if (!place) return;
      const saved = await unwrap(WorkflowService.SaveResult(place.run, place.node, place.port, item), []);
      if (saved.length > 0) toast(saved.length === 1 ? t('flow.saved_one', { name: saved[0] ?? '' }) : t('flow.saved_many', { n: String(saved.length) }));
    });
  return { busy, start };
}
