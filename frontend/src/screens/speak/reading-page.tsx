import { CircleAlert, CircleCheck, Download, Ear, LoaderCircle, Pause, Pencil, Play, RefreshCw, RotateCcw, Square } from 'lucide-react';
import { useRef, useState } from 'react';
import type { SpeakView } from '../../api/localai/internal/api';
import type { Line, Reading } from '../../api/localai/internal/speak';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Dialog } from '../../components/dialog';
import { FFmpegCard } from '../../components/ffmpeg-card';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { ProgressBar } from '../../components/progress-bar';
import { RadioGroup } from '../../components/radio-group';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { CallError } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { lettersOver } from '../../lib/count-letters';
import { formatDuration } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { Panel } from '../fashion/panel';
import { PaceFields } from './pace';
import { heardOf, lengthOf, type Player, type Playing } from './player';
import { useSpeakStore } from './speak-context';
import { isThere } from './speak-store';
import { VoiceDialog, VoiceLine } from './voice';

const MOST_SAY = 1000;
const clock = (ms: number) => `${String(Math.floor(ms / 60_000)).padStart(2, '0')}:${String(Math.floor(ms / 1000) % 60).padStart(2, '0')}`;

export function ReadingPage({ view, reading, player, playing, onBack }: { view: SpeakView; reading: Reading; player: Player; playing: Playing; onBack: () => void }) {
  const store = useSpeakStore();
  const toast = useToast();
  const { busy, run } = useAction();
  const [open, setOpen] = useState<'voices' | 'save' | Line | null>(null);
  const [needsFFmpeg, setNeedsFFmpeg] = useState(false);
  const lines = reading.lines ?? [];
  const heard = heardOf(lines);
  const working = reading.state === 'running';
  const doubts = lines.filter(({ doubt }) => doubt);
  const voice = view.voices?.find(({ name }) => name === reading.voice);
  const redo = (line: Line, say = line.say) => { player.rewind(); void run(() => store.redo(line.seq, say)); };
  const save = (kind: string) =>
    void run(async () => {
      try {
        const name = await store.save(kind);
        if (name) toast(t('speak.saved', { name }));
      } catch (error) {
        if (!(error instanceof CallError && error.code === 'sound_no_decoder')) throw error;
        setNeedsFFmpeg(true);
      }
    });
  return (
    <Panel
      title={t('job.voice')}
      subtitle={reading.title}
      onBack={onBack}
      say={t(working ? 'speak.say_working' : 'speak.say_label')}
      buttons={working ? (
        <Button icon={Square} disabled={busy} onClick={() => void run(store.stop)}>{t('fashion.stop')}</Button>
      ) : (
        <>
          <Button variant="ghost" onClick={() => store.compose(true)}>{t('speak.another')}</Button>
          <Button variant="primary" icon={Download} loading={busy} disabled={!lines.some(isThere)} onClick={() => setOpen('save')}>{t('speak.save')}</Button>
        </>
      )}
    >
      <State view={view} reading={reading} lines={lines} doubts={doubts} busy={busy} onRedo={redo} onGoOn={() => void run(store.goOn)} />
      {needsFFmpeg && <FFmpegCard onReady={() => { setNeedsFFmpeg(false); save('m4a'); }} />}
      <Card>
        <Whole lines={heard} player={player} playing={playing} />
        <div className="mt-3 flex items-center gap-3 border-t border-border pt-3">
          {voice && <VoiceLine voice={voice} />}
          <Button size="sm" disabled={busy || working} onClick={() => setOpen('voices')}>{t('speak.change')}</Button>
        </div>
        <div className="mt-3 border-t border-border pt-3"><PaceFields speed={reading.speed} gap={reading.gap} onChange={(speed, gap) => { player.rewind(); void run(() => store.pace(speed, gap)); }} /></div>
      </Card>
      <Card title={t('speak.lines')}>
        <ul className="-mx-2">
          {lines.map((line) => <Row key={line.seq} line={line} player={player} playing={playing} still={busy || working} onFix={() => setOpen(line)} onRedo={() => redo(line)} />)}
        </ul>
      </Card>
      {open === 'voices' && <VoiceDialog voices={view.voices ?? []} now={reading.voice} say={t('speak.choose_again')} player={player} playing={playing} onClose={() => setOpen(null)} onPick={(name) => { if (name === reading.voice) return; player.rewind(); void run(() => store.voice(name)); }} />}
      {open === 'save' && <SaveDialog onClose={() => setOpen(null)} onSave={save} />}
      {open && typeof open === 'object' && <FixDialog line={open} onClose={() => setOpen(null)} onSay={(say) => redo(open, say)} />}
    </Panel>
  );
}

/** How far it is, or how it ended. */
function State({ view, reading, lines, doubts, busy, onRedo, onGoOn }: { view: SpeakView; reading: Reading; lines: Line[]; doubts: Line[]; busy: boolean; onRedo: (line: Line) => void; onGoOn: () => void }) {
  const read = lines.filter(({ state }) => state !== 'waiting').length;
  const checked = lines.filter(({ state }) => state === 'heard').length;
  const total = String(lines.length);
  const again = (label: string) => <Button size="sm" icon={RotateCcw} disabled={busy} onClick={onGoOn}>{label}</Button>;
  if (reading.state === 'running') {
    const reads = read < lines.length;
    const text = reads ? t('speak.reading', { n: String(read + 1), total }) : t('speak.checking', { n: String(Math.min(checked + 1, lines.length)), total });
    return (
      <Card>
        <p className="mb-2.5 flex items-center gap-2.5" role="status"><LoaderCircle className="size-4 shrink-0 animate-spin text-accent" aria-hidden /><b className="font-semibold">{text}</b></p>
        <ProgressBar label={text} percent={Math.round(((reads ? read : checked) / lines.length) * 100)} />
        {reads && view.listens && <p className="mt-2 text-[13px] text-text-secondary">{t('speak.then_checking')}</p>}
      </Card>
    );
  }
  if (reading.state === 'failed') return <Note tone="err" icon={CircleAlert} title={t('speak.failed')} action={again(t('common.retry'))}>{t(reading.code === 'disk_full' ? 'speak.failed_disk' : 'speak.failed_text')}</Note>;
  if (reading.state === 'stopped' && read < lines.length) return <Note tone="muted" icon={Square} title={t('speak.stopped', { n: String(read), total })} action={again(t('speak.go_on'))}>{t('speak.stopped_text')}</Note>;
  const broken = lines.filter(({ state }) => state === 'failed').length;
  if (broken) return <Note tone="warn" icon={CircleAlert} title={t('speak.broken', { n: String(broken) })} action={again(t('common.retry'))}>{t('speak.broken_text')}</Note>;
  const [doubt] = doubts;
  if (doubt) return <Note tone="warn" icon={Ear} title={t('speak.doubts', { n: String(doubts.length) })} action={doubts.length === 1 && <Button size="sm" icon={RefreshCw} disabled={busy} onClick={() => onRedo(doubt)}>{t('speak.redo_that')}</Button>}>{t('speak.doubts_text')}</Note>;
  const all = checked === lines.length;
  return <Note tone="ok" icon={CircleCheck} title={t('speak.done', { time: formatDuration(lengthOf(lines) / 1000) })}>{t(all ? 'speak.done_checked' : 'speak.done_text')}</Note>;
}

function Whole({ lines, player, playing }: { lines: Line[]; player: Player; playing: Playing }) {
  const on = playing.what === 'all';
  const total = lengthOf(lines);
  const at = Math.min(playing.at, total);
  return (
    <div className="flex items-center gap-3">
      <IconButton icon={on ? Pause : Play} label={t(on ? 'speak.pause' : 'speak.play_all')} disabled={!lines.length} onClick={() => (on ? player.stop() : player.all(lines, at))} />
      <span className="text-[13px] tabular-nums text-text-secondary">{clock(at)}</span>
      <input
        type="range"
        aria-label={t('speak.place')}
        aria-valuetext={clock(at)}
        disabled={!lines.length}
        min={0}
        max={Math.max(total, 1)}
        step={100}
        value={at}
        onChange={(event) => player.all(lines, Number(event.target.value))}
        className={cn('slider block h-5 min-w-0 flex-1 cursor-pointer rounded', FOCUS)}
        style={{ '--filled': `${total ? (at / total) * 100 : 0}%` } as React.CSSProperties}
      />
      <span className="text-[13px] tabular-nums text-text-secondary">{clock(total)}</span>
    </div>
  );
}

function Row({ line, player, playing, still, onFix, onRedo }: { line: Line; player: Player; playing: Playing; /** Nothing can be changed now. */ still: boolean; onFix: () => void; onRedo: () => void }) {
  const alone = playing.what === `line ${line.seq}`;
  const sounds = playing.line === line.seq;
  return (
    <li aria-current={sounds || undefined} className={cn('flex items-start gap-2 rounded-xl px-2 py-1.5', line.opens && line.seq > 0 && 'mt-3', sounds ? 'bg-accent/8' : line.doubt && 'bg-warning/12')}>
      <IconButton size="sm" icon={alone ? Pause : Play} label={t(alone ? 'speak.pause' : 'speak.play')} disabled={!isThere(line)} onClick={() => (alone ? player.stop() : player.line(line))} />
      <div className={cn('min-w-0 flex-1 py-1 leading-relaxed [overflow-wrap:anywhere]', line.state === 'waiting' && 'text-text-muted')}>
        <p>{line.text}</p>
        {line.say && <p className="text-[13px] text-text-secondary">{t('speak.says', { text: line.say })}</p>}
      </div>
      {line.doubt && <span className="mt-1.5 inline-flex shrink-0 items-center gap-1 text-[13px] text-warning-text"><Ear className="size-3.5" aria-hidden />{t('speak.doubt')}</span>}
      {line.state === 'failed' && <span className="mt-1.5 inline-flex shrink-0 items-center gap-1 text-[13px] text-error"><CircleAlert className="size-3.5" aria-hidden />{t('speak.not_read')}</span>}
      <IconButton size="sm" icon={Pencil} label={t('speak.fix')} disabled={still} onClick={onFix} />
      <IconButton size="sm" icon={RefreshCw} label={t('speak.redo')} disabled={still} onClick={onRedo} />
    </li>
  );
}

function FixDialog({ line, onClose, onSay }: { line: Line; onClose: () => void; onSay: (say: string) => void }) {
  const first = useRef<HTMLTextAreaElement>(null);
  const [say, setSay] = useState(line.say || line.text);
  return (
    <Dialog
      title={t('speak.fix_title')}
      text={t('speak.fix_text')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" icon={RefreshCw} disabled={!say.trim() || lettersOver(say, MOST_SAY) > 0} onClick={() => { onClose(); onSay(say); }}>{t('speak.redo_yes')}</Button>
        </>
      }
    >
      <div className="text-text-primary">
        <p className="mb-1.5 text-[13px] font-medium text-text-secondary">{t('speak.written')}</p>
        <p className="mb-3 rounded-lg bg-surface-tertiary px-3 py-2 text-text-secondary">{line.text}</p>
        <TextArea ref={first} label={t('speak.say')} rows={3} most={MOST_SAY} value={say} onChange={setSay} />
      </div>
    </Dialog>
  );
}

const KINDS = [['m4a', 'speak.m4a', 'speak.m4a_text'], ['wav', 'speak.wav', 'speak.wav_text']] as const;

function SaveDialog({ onClose, onSave }: { onClose: () => void; onSave: (kind: string) => void }) {
  const first = useRef<HTMLButtonElement>(null);
  const [kind, setKind] = useState<'m4a' | 'wav'>('m4a');
  return (
    <Dialog
      title={t('speak.save')}
      first={first}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" onClick={() => { onClose(); onSave(kind); }}>{t('speak.save_yes')}</Button>
        </>
      }
    >
      <RadioGroup
        first={first}
        label={t('speak.kind')}
        value={kind}
        onChange={setKind}
        columns={2}
        className="grid grid-cols-2 gap-2"
        optionClass="rounded-xl border border-border bg-surface-primary px-3.5 py-3 text-left aria-checked:border-accent aria-checked:bg-accent/5"
        options={KINDS.map(([value, name, text]) => ({ value, content: <><b className="block font-semibold text-text-primary">{t(name)}</b><span className="text-[13px] text-text-secondary">{t(text)}</span></> }))}
      />
    </Dialog>
  );
}
