import { AudioLines, FileX, FolderOpen, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Button } from '../../components/button';
import { LoadFailed, Loading } from '../../components/call-state';
import { Card } from '../../components/card';
import { FFmpegCard } from '../../components/ffmpeg-card';
import { FileBadge } from '../../components/file-badge';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { Pill } from '../../components/pill';
import { Select } from '../../components/select';
import { TextField } from '../../components/text-field';
import { PagePanel } from '../../layout/page-panel';
import { formatDuration } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { FamilyCard } from '../models/family-card';
import { familiesFor } from '../models/families';
import { useModels, useModelsStore } from '../models/models-context';
import { LANGUAGES } from '../translate/languages';
import { RecordingRow } from './recording-row';
import { splitWords } from './recording-text';
import { TranscriptPage } from './transcript-page';
import { useTranscripts, useTranscriptsStore } from './transcripts-context';

/** Recordings and videos become text here. A finished one opens on the same page. */
export function TranscribeScreen({ onBack }: { onBack: () => void }) {
  const shown = useTranscripts((state) => state.shown);
  return shown ? <TranscriptPage transcript={shown} /> : <Overview onBack={onBack} />;
}

function Overview({ onBack }: { onBack: () => void }) {
  const models = useModelsStore();
  const view = useModels((state) => state.view);
  const refused = useTranscripts((state) => state.refused);
  const needsFFmpeg = useTranscripts((state) => state.needsFFmpeg);
  const { pickAgain } = useTranscriptsStore();
  useEffect(() => void models.load(), [models]);
  const list = view.status === 'ready' ? view.data.models : null;
  const missing = !!list && !list.some((model) => model.used_for.includes('speech'));
  const suggested = missing ? familiesFor(list, 'speech').suggested : null;
  return (
    <PagePanel title={t('job.transcribe')} subtitle={t('transcript.stays')} onBack={onBack} focusTitle>
      {missing && (
        <section className="flex flex-col gap-2">
          <p className="text-[13px] text-text-secondary">{t(suggested ? 'transcript.needs_model' : 'transcript.no_model')}</p>
          {suggested && <FamilyCard levels={suggested} role="speech" suggested />}
        </section>
      )}
      <PickArea ready={!missing} />
      {needsFFmpeg && <FFmpegCard onReady={pickAgain} />}
      {refused && <Note tone="err" icon={FileX}>{refused}</Note>}
      <Recordings />
    </PagePanel>
  );
}

const SPOKEN = [{ value: '', label: t('language.auto') }, ...LANGUAGES];

function PickArea({ ready }: { ready: boolean }) {
  const store = useTranscriptsStore();
  const picked = useTranscripts((state) => state.picked);
  const [language, setLanguage] = useState('vi');
  const [words, setWords] = useState('');
  const { busy, run } = useAction();
  if (!picked) {
    return (
      <div className="flex flex-col items-center gap-2 rounded-[var(--radius-panel)] border-[1.5px] border-dashed border-text-muted/60 bg-surface-primary px-5 py-7 text-center">
        <AudioLines className="size-7 text-cat-audio" aria-hidden />
        <b className="font-semibold">{t('transcript.pick_title')}</b>
        <span className="text-caption text-text-muted">{t('transcript.pick_text')}</span>
        <Button icon={FolderOpen} loading={busy} onClick={() => void run(store.pick)}>{t(busy ? 'transcript.reading' : 'document.pick')}</Button>
      </div>
    );
  }
  return (
    <Card>
      <div className="flex min-w-0 items-center gap-3">
        <FileBadge name={picked.name} />
        <b className="min-w-0 font-semibold [overflow-wrap:anywhere]">{picked.name}</b>
        <span className="flex-1"><Pill>{formatDuration(picked.length_ms / 1000)}</Pill></span>
        <IconButton icon={X} label={t('document.unpick')} disabled={busy} onClick={() => void run(store.unpick)} />
      </div>
      <div className="mt-4 grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-3.5">
        <Select label={t('transcript.language')} options={SPOKEN} value={language} onChange={setLanguage} />
        <TextField label={t('transcript.words')} placeholder={t('transcript.words_hint')} value={words} onChange={setWords} />
      </div>
      <div className="mt-4 flex justify-end">
        <Button variant="primary" icon={AudioLines} loading={busy} disabled={!ready} onClick={() => void run(() => store.start(language, splitWords(words)))}>{t('transcript.start')}</Button>
      </div>
    </Card>
  );
}

function Recordings() {
  const store = useTranscriptsStore();
  const list = useTranscripts((state) => state.list);
  if (list.status === 'loading') return <Loading />;
  if (list.status === 'failed') return <LoadFailed message={list.message} onRetry={() => void store.load()} />;
  if (list.data.length === 0) return null;
  return (
    <Card title={t('transcript.list')}>
      <ul>{list.data.map((item) => <RecordingRow key={item.id} item={item} />)}</ul>
    </Card>
  );
}
