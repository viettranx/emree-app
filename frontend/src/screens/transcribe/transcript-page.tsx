import { Captions, Clock3, Copy, Download, FileText, MicOff, TriangleAlert } from 'lucide-react';
import { memo, useRef, useState } from 'react';
import { TranscriptService } from '../../api/localai/internal/api';
import type { TextLine, Transcript } from '../../api/localai/internal/workflows/transcribe';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Empty } from '../../components/empty';
import { IconButton } from '../../components/icon-button';
import { MenuList } from '../../components/menu';
import { Segmented } from '../../components/segmented';
import { StateIcon } from '../../components/state-icon';
import { useToast } from '../../components/toast';
import { PagePanel } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { useCopyText } from '../../lib/copy-text';
import { formatDuration } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { formatPlace, tellDoubt } from './recording-text';
import { useTranscriptsStore } from './transcripts-context';

type Which = 'all' | 'doubts';

/** The text of one recording. It grows while the recording is still in work, and can be changed when it is done. */
export function TranscriptPage({ transcript }: { transcript: Transcript }) {
  const { id, name, state, length_ms, done_ms, text, doubts } = transcript;
  const store = useTranscriptsStore();
  const copy = useCopyText();
  const [which, setWhich] = useState<Which>('all');
  const done = state === 'done';
  const only = which === 'doubts' && doubts > 0;
  const lines = only ? text.filter((line) => line.doubt) : text;
  const options = [
    { value: 'all', label: t('transcript.all') },
    { value: 'doubts', label: t('transcript.doubts', { n: String(doubts) }) },
  ] as const;
  return (
    <PagePanel
      title={name}
      subtitle={done ? formatDuration(length_ms / 1000) : t('transcript.heard', { done: formatPlace(done_ms), total: formatPlace(length_ms) })}
      onBack={store.hide}
      focusTitle
      actions={
        text.length > 0 && (
          <>
            <IconButton icon={Copy} label={t('transcript.copy')} onClick={() => void copy(text.map((line) => line.text).filter(Boolean).join('\n'))} />
            <SaveButton id={id} />
          </>
        )
      }
    >
      {done && doubts > 0 && <Segmented label={t('transcript.which')} options={options} value={only ? 'doubts' : 'all'} onChange={setWhich} />}
      {text.length === 0 ? (
        <Empty icon={MicOff} title={t(done ? 'transcript.nothing' : 'transcript.nothing_yet')} text={t(done ? 'transcript.nothing_text' : 'transcript.nothing_yet_text')} />
      ) : (
        <Card><ul>{lines.map((line) => <Line key={line.seq} id={id} line={line} fixed={!done} />)}</ul></Card>
      )}
    </PagePanel>
  );
}

function SaveButton({ id }: { id: string }) {
  const toast = useToast();
  const { busy, run } = useAction();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const save = (kind: 'text' | 'times' | 'srt') => () =>
    void run(async () => {
      const name = await unwrap(TranscriptService.Save(id, kind), '');
      if (name) toast(t('document.saved', { name }));
    });
  const close = (returnFocus: boolean) => {
    setOpen(false);
    if (returnFocus) trigger.current?.focus();
  };
  return (
    <>
      <Button ref={trigger} variant="primary" size="sm" icon={Download} loading={busy} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>{t('transcript.save')}</Button>
      {open && (
        <MenuList
          label={t('transcript.save')}
          trigger={trigger}
          onClose={close}
          items={[
            { label: t('transcript.save_text'), icon: FileText, onSelect: save('text') },
            { label: t('transcript.save_times'), icon: Clock3, onSelect: save('times') },
            { label: t('transcript.save_srt'), icon: Captions, onSelect: save('srt') },
          ]}
        />
      )}
    </>
  );
}

/** Thousands of lines are possible, so the ones out of sight are not laid out. */
const Line = memo(({ id, line, fixed }: { id: string; line: TextLine; fixed: boolean }) => {
  const [editing, setEditing] = useState(false);
  const { seq, start_ms, text, doubt } = line;
  return (
    <li className="flex min-w-0 items-start gap-3 rounded-lg px-1.5 py-1.5 [contain-intrinsic-size:auto_36px] [content-visibility:auto] hover:bg-surface-tertiary/50">
      <span className="w-16 shrink-0 pt-1 text-caption tabular-nums text-text-muted">{formatPlace(start_ms)}</span>
      {editing ? (
        <LineEditor id={id} line={line} onClose={() => setEditing(false)} />
      ) : fixed ? (
        <p className="min-w-0 flex-1 px-1.5 py-0.5 leading-6 [overflow-wrap:anywhere]">{text}</p>
      ) : (
        <button type="button" aria-label={t('transcript.edit_line', { text: text || t('transcript.removed_line') })} data-tip={t('transcript.edit_tip')} onClick={() => setEditing(true)} className={cn('min-w-0 flex-1 cursor-text rounded-md px-1.5 py-0.5 text-left leading-6 [overflow-wrap:anywhere]', !text && 'italic text-text-muted', FOCUS)}>
          {text || t('transcript.removed_line')}
        </button>
      )}
      {doubt && !editing && <StateIcon key={seq} icon={TriangleAlert} tone="slow" label={tellDoubt(doubt)} />}
    </li>
  );
});

function LineEditor({ id, line: { seq, text }, onClose }: { id: string; line: TextLine; onClose: () => void }) {
  const store = useTranscriptsStore();
  const { busy, run } = useAction();
  const [draft, setDraft] = useState(text);
  const save = async () => {
    if (draft.trim() === text || (await run(() => store.edit(id, seq, draft)))) onClose();
  };
  return (
    <div className="min-w-0 flex-1">
      <textarea
        ref={(field) => field?.focus()}
        rows={Math.min(8, Math.ceil(draft.length / 90) + 1)}
        value={draft}
        disabled={busy}
        aria-label={t('transcript.edit')}
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) return; // Vietnamese typing uses Enter to finish a word
          if (event.key === 'Escape') onClose();
          else if (event.key === 'Enter') void save();
          else return;
          event.preventDefault();
        }}
        className={cn('w-full resize-none rounded-md border border-border bg-surface-primary px-1.5 py-0.5 leading-6', FOCUS)}
      />
      <div className="mt-1 flex justify-end gap-2">
        <Button size="sm" disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
        <Button size="sm" variant="primary" loading={busy} onClick={() => void save()}>{t('transcript.keep')}</Button>
      </div>
    </div>
  );
}
