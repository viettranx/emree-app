import { Pause, Play } from 'lucide-react';
import { useRef, useState } from 'react';
import type { Voice } from '../../api/localai/internal/speak';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { IconButton } from '../../components/icon-button';
import { Pill } from '../../components/pill';
import { RadioGroup } from '../../components/radio-group';
import { Segmented } from '../../components/segmented';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import type { Player, Playing } from './player';

const REGION = { north: 'speak.north', central: 'speak.central', south: 'speak.south' } as const;
const STYLE = { natural: 'speak.natural', news: 'speak.news', story: 'speak.story' } as const;
const HUE = { north: 'bg-info/20', central: 'bg-warning/20', south: 'bg-success/20' };
type Region = keyof typeof REGION;
const REGIONS = [{ value: 'all', label: t('speak.all') }, ...(Object.keys(REGION) as Region[]).map((value) => ({ value, label: t(REGION[value]) }))] as const;

/** Who reads: first letter, name, where from and how. */
export function VoiceLine({ voice }: { voice: Voice }) {
  const region = voice.region as Region;
  return (
    <span className="flex min-w-0 flex-1 items-center gap-3 text-left">
      <span aria-hidden className={cn('grid size-10 shrink-0 place-items-center rounded-full font-semibold text-text-primary', HUE[region])}>{voice.name.split(' ').at(-1)?.[0]}</span>
      <span className="min-w-0 flex-1">
        <b className="mb-1 block font-semibold text-text-primary">{voice.name}</b>
        <span className="flex flex-wrap gap-1">
          <Pill>{t(REGION[region])}</Pill>
          <Pill>{t(voice.gender === 'male' ? 'speak.male' : 'speak.female')}</Pill>
          <Pill>{t(STYLE[voice.style as keyof typeof STYLE])}</Pill>
        </span>
      </span>
    </span>
  );
}

export function SampleButton({ name, player, playing, disabled }: { name: string; player: Player; playing: Playing; disabled?: boolean }) {
  const on = playing.what === `voice ${name}`;
  return <IconButton icon={on ? Pause : Play} label={on ? t('speak.pause') : t('speak.sample', { name })} disabled={disabled} onClick={() => (on ? player.stop() : player.voice(name))} />;
}

export function VoiceDialog({ voices, now, say, player, playing, onClose, onPick }: { voices: Voice[]; now: string; /** What the choice leads to. */ say: string; player: Player; playing: Playing; onClose: () => void; onPick: (name: string) => void }) {
  const first = useRef<HTMLButtonElement>(null);
  const [region, setRegion] = useState<'all' | Region>('all');
  const [picked, setPicked] = useState(now);
  const shown = voices.filter((voice) => region === 'all' || voice.region === region);
  const close = () => {
    player.stop();
    onClose();
  };
  return (
    <Dialog
      wide
      title={t('speak.choose')}
      text={say}
      first={first}
      onClose={close}
      footer={
        <>
          <span className="mr-auto flex items-center gap-2 text-[13px] text-text-primary">
            <SampleButton name={picked} player={player} playing={playing} />
            {t('speak.sample', { name: picked })}
          </span>
          <Button onClick={close}>{t('common.cancel')}</Button>
          <Button variant="primary" onClick={() => { close(); onPick(picked); }}>{t('speak.use')}</Button>
        </>
      }
    >
      <Segmented label={t('speak.region')} options={REGIONS} value={region} onChange={setRegion} />
      <RadioGroup
        first={first}
        label={t('speak.voice')}
        columns={2}
        value={picked}
        onChange={(name) => { setPicked(name); player.stop(); }}
        className="grid min-h-[300px] grid-cols-2 content-start gap-2 p-0.5"
        optionClass="flex rounded-xl border border-border bg-surface-primary p-2.5 aria-checked:border-accent aria-checked:bg-accent/5"
        options={shown.map((voice) => ({ value: voice.name, content: <VoiceLine voice={voice} /> }))}
      />
    </Dialog>
  );
}
