import { Cpu, Download, FolderOpen, Volume2 } from 'lucide-react';
import { useState } from 'react';
import type { FashionPack, SpeakView } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { ListRow } from '../../components/list-row';
import { Note } from '../../components/note';
import { TextArea } from '../../components/text-area';
import { useToast } from '../../components/toast';
import { lettersOver } from '../../lib/count-letters';
import { formatBytes, formatDuration } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { PackState, usePackBusy } from '../fashion/pack-state';
import { Panel } from '../fashion/panel';
import { PaceFields } from './pace';
import type { Player, Playing } from './player';
import { useSpeak, useSpeakStore } from './speak-context';
import { SampleButton, VoiceDialog, VoiceLine } from './voice';

/** How many letters the voices read in a second. */
const PACE = 12;
/** The program stays on the disk as it was fetched, and once more unpacked. */
const UNPACKED = 3.3e8;

export function WritePage({ view, player, playing, onBack }: { view: SpeakView; player: Player; playing: Playing; onBack: () => void }) {
  const store = useSpeakStore();
  const { order } = useSpeak();
  const confirm = useConfirm();
  const toast = useToast();
  const { busy, run } = useAction();
  const picking = useAction();
  const [choosing, setChoosing] = useState(false);
  const { pack, reading } = view;
  const voices = view.voices ?? [];
  const voice = voices.find(({ name }) => name === order.voice) ?? voices[0];
  const letters = order.text.trim().length;
  const start = () =>
    void run(async () => {
      const lost = reading && !reading.saved && reading.lines?.some(({ state }) => state !== 'waiting');
      if (lost && !(await confirm({ title: t('speak.replace_title'), text: t('speak.replace_text', { name: reading.title }), confirmLabel: t('speak.replace') }))) return;
      player.rewind();
      await store.start();
    });
  const pick = () => void picking.run(async () => { if (await store.pick()) toast(t('speak.cut')); });
  return (
    <Panel
      title={t('job.voice')}
      subtitle={t('speak.subtitle')}
      onBack={onBack}
      buttons={<Button variant="primary" icon={Volume2} loading={busy} disabled={picking.busy || !pack?.ready || !letters || lettersOver(order.text, view.most) > 0} onClick={start}>{t('speak.start')}</Button>}
    >
      {pack && <VoicesNote pack={pack} />}
      {reading && (
        <Card>
          <ListRow icon={Volume2} tone="accent" title={reading.title} detail={t(reading.saved ? 'speak.last_saved' : 'speak.last')}>
            <Button size="sm" onClick={() => store.compose(false)}>{t('speak.open')}</Button>
          </ListRow>
        </Card>
      )}
      <Card>
        <TextArea label={t('speak.text')} rows={9} most={view.most} placeholder={t('speak.example')} value={order.text} onChange={(text) => store.write({ text, ...(!text && { title: '' }) })} />
        <div className="mt-2 flex items-center gap-2">
          <span className="min-w-0 flex-1 truncate text-caption text-text-muted">{[order.title, letters > 0 && t('speak.about', { time: formatDuration(letters / PACE / order.speed) })].filter(Boolean).join(' · ')}</span>
          <Button size="sm" variant="ghost" icon={FolderOpen} disabled={picking.busy} onClick={pick}>{t('speak.pick')}</Button>
        </div>
      </Card>
      <Card title={t('speak.voice')}>
        <div className="flex items-center gap-3">
          {voice && <VoiceLine voice={voice} />}
          {voice && <SampleButton name={voice.name} player={player} playing={playing} disabled={!pack?.ready} />}
          <Button size="sm" onClick={() => setChoosing(true)}>{t('speak.change')}</Button>
        </div>
      </Card>
      <Card><PaceFields speed={order.speed} gap={order.gap} onChange={(speed, gap) => store.write({ speed, gap })} /></Card>
      {pack?.ready && <VoicesRoom pack={pack} />}
      {choosing && voice && <VoiceDialog voices={voices} now={voice.name} say={t('speak.choose_text')} player={player} playing={playing} onClose={() => setChoosing(false)} onPick={(name) => store.write({ voice: name })} />}
    </Panel>
  );
}

function VoicesNote({ pack }: { pack: FashionPack }) {
  const store = useSpeakStore();
  const { busy, run } = useAction();
  const moving = usePackBusy(pack);
  if (pack.ready) return null;
  const fetch = () => void run(store.fetch);
  if (moving) return <PackState pack={pack} title={pack.name} named busy={busy} onAgain={fetch} />;
  return (
    <Note tone="info" icon={Download} title={t('picture.pack_needed', { name: pack.name, size: formatBytes(pack.size) })} action={<Button size="sm" variant="primary" disabled={busy} onClick={fetch}>{t('picture.pack_get')}</Button>}>
      {t('speak.pack_text')}
    </Note>
  );
}

function VoicesRoom({ pack }: { pack: FashionPack }) {
  const store = useSpeakStore();
  const confirm = useConfirm();
  const { busy, run } = useAction();
  const size = formatBytes(pack.size + UNPACKED);
  const remove = async () => {
    const yes = await confirm({ title: t('picture.pack_remove_title', { name: pack.name }), text: t('speak.pack_remove_text', { size }), confirmLabel: t('picture.pack_remove'), danger: true });
    if (yes) await run(store.removePack);
  };
  return (
    <p className="flex flex-wrap items-center gap-x-1 text-caption text-text-muted">
      <Cpu className="mr-1 size-3.5" aria-hidden />
      {t('picture.pack_uses', { name: pack.name, size })}
      <Button size="sm" variant="ghost" className="-ml-2.5" disabled={busy} onClick={() => void remove()}>{t('picture.pack_remove')}</Button>
    </p>
  );
}
