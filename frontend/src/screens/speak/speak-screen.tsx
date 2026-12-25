import { useEffect } from 'react';
import { Loading, LoadFailed } from '../../components/call-state';
import { useToast } from '../../components/toast';
import { t } from '../../lib/translate';
import { Panel } from '../fashion/panel';
import { usePlayer } from './player';
import { ReadingPage } from './reading-page';
import { useSpeak, useSpeakStore } from './speak-context';
import { WritePage } from './write-page';

/** Reads a text aloud. */
export function SpeakScreen({ onBack }: { onBack: () => void }) {
  const store = useSpeakStore();
  const { view, writing } = useSpeak();
  const toast = useToast();
  const [player, playing] = usePlayer((message) => toast(message, 'err'));
  useEffect(() => void store.load(), [store]);
  if (view.status !== 'ready') return <Panel title={t('job.voice')} subtitle={t('speak.subtitle')} onBack={onBack}>{view.status === 'failed' ? <LoadFailed message={view.message} onRetry={() => void store.load()} /> : <Loading />}</Panel>;
  const { reading } = view.data;
  if (!reading || writing) return <WritePage view={view.data} player={player} playing={playing} onBack={onBack} />;
  return <ReadingPage view={view.data} reading={reading} player={player} playing={playing} onBack={onBack} />;
}
