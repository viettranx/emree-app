import { AudioLines, Bot, Check, ChevronRight, CircleAlert, Copy, Cpu, Download, Info, Library, RefreshCw, TriangleAlert, X, type LucideIcon } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { State } from '../../api/localai/internal/driver';
import type { Machine } from '../../api/localai/internal/models';
import { State as VCState } from '../../api/localai/internal/vcruntime';
import { Button } from '../../components/button';
import { Fold } from '../../components/fold';
import { IconButton } from '../../components/icon-button';
import { ProgressBar } from '../../components/progress-bar';
import { Spinner } from '../../components/spinner';
import { StateIcon } from '../../components/state-icon';
import { cn, FOCUS } from '../../lib/class-names';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useCopyText } from '../../lib/copy-text';
import { useFFmpeg } from '../../lib/use-ffmpeg';
import type { Driver } from './use-driver';
import type { VC } from './use-vc';

const INSTALL_LINE = 'sudo ubuntu-drivers install';

type Props = {
  machine: Machine;
  engineReady: boolean;
  driver: Driver;
  vc: VC;
  /** The machine is being looked at again. */
  checking: boolean;
  onCheck: () => void;
};

/** What the app needs on this machine. One quiet line when all of it is there. */
export function MachineParts({ machine, engineReady, driver, vc, checking, onCheck }: Props) {
  const sound = useFFmpeg();
  const copy = useCopyText();
  const [open, setOpen] = useState(false);
  const card = cardRow(machine, driver);
  const rows = [
    { key: 'ai', fine: engineReady, node: <Row key="ai" icon={Bot} name={t('parts.ai')} text={t(engineReady ? 'parts.ai_text' : 'parts.ai_broken')} mark={engineReady ? <Fine /> : <StateIcon icon={CircleAlert} tone="bad" label={t('parts.broken')} />} /> },
    ...(vc.missing ? [{ key: 'vc', fine: false, node: <VCRow key="vc" {...vc} /> }] : []),
    ...(card ? [card] : []),
    { key: 'sound', fine: !sound.now || sound.now.ready, node: <SoundRow key="sound" {...sound} /> },
  ];
  const again = () => {
    void sound.look();
    onCheck();
  };
  const box = 'overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-secondary shadow-[var(--shadow-1)]';
  if (checking) return <section aria-label={t('parts.title')} className={box}><Looking /></section>;
  if (rows.every(({ fine }) => fine)) {
    return (
      <section aria-label={t('parts.title')} className={box}>
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className={cn('flex w-full cursor-pointer items-center gap-3 rounded-[var(--radius-panel)] px-4 py-3 text-left', FOCUS)}>
          <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-success/12 text-success"><Check className="size-3.5" aria-hidden /></span>
          <b className="flex-1 font-semibold">{t('parts.all_there')}</b>
          <ChevronRight className={cn('size-4 shrink-0 text-text-secondary transition-transform duration-200 motion-reduce:transition-none', open && 'rotate-90')} aria-hidden />
        </button>
        {open && <div className="border-t border-border">{rows.map(({ node }) => node)}</div>}
      </section>
    );
  }
  const old = machine.driver === 'old';
  const byHand = driver.can_install && machine.driver && [State.Idle, State.Failed, State.Refused].includes(driver.state);
  return (
    <>
      <section aria-label={t('parts.title')} className={box}>
        <div className="flex min-h-12 items-center gap-2.5 border-b border-border px-4 py-1.5">
          <h2 className="flex-1 text-[14.5px] font-semibold">{t('parts.title')}</h2>
          <Button variant="ghost" size="sm" icon={RefreshCw} disabled={driver.state === State.Installing || vc.state === VCState.Fetching || vc.state === VCState.Installing} onClick={again}>{t('parts.again')}</Button>
        </div>
        {[...rows].sort((a, b) => Number(a.fine) - Number(b.fine)).map(({ node }) => node)}
      </section>
      {byHand && (
        <Fold title={t('models.advanced')}>
          {old && <p className="text-[13px] text-text-secondary">{t('parts.driver_versions', { have: machine.driver_version, need: String(driver.least) })}</p>}
          <div className="flex flex-col gap-2">
            <p className="text-[13px] text-text-secondary">{t('parts.driver_by_hand')}</p>
            <div className="flex min-w-0 items-center gap-2 rounded-lg border border-border bg-surface-tertiary py-1 pl-3 pr-1">
              <code className="min-w-0 flex-1 font-mono text-[12.5px] [overflow-wrap:anywhere]">{INSTALL_LINE}</code>
              <IconButton icon={Copy} label={t('parts.copy')} size="sm" onClick={() => void copy(INSTALL_LINE)} />
            </div>
          </div>
        </Fold>
      )}
    </>
  );
}

/** While nothing is known yet. */
export const PartsLooking = () => (
  <section aria-label={t('parts.title')} className="overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-secondary shadow-[var(--shadow-1)]"><Looking /></section>
);

function Looking() {
  const wait = <span role="img" aria-label={t('parts.checking')} data-tip={t('parts.checking')} className="grid size-7 place-items-center text-info"><Spinner /></span>;
  return (
    <>
      <Row icon={Cpu} name={t('parts.card')} text={t('parts.card_text')} mark={wait} />
      <Row icon={Bot} name={t('parts.ai')} text={t('parts.ai_text')} mark={wait} />
      <Row icon={AudioLines} name="FFmpeg" text={t('parts.sound_text')} mark={wait} />
    </>
  );
}

const Fine = () => <StateIcon icon={Check} tone="ready" label={t('parts.there')} />;

/** Nothing for a machine without a card of its own: there is no driver to speak of. */
function cardRow(machine: Machine, driver: Driver) {
  if (!machine.unused && (!machine.gpu || machine.unified)) return null;
  const row = (mark: ReactNode, text: string, act?: ReactNode) => ({ key: 'card', fine: !machine.unused, node: <Row key="card" icon={Cpu} name={t('parts.card')} text={text} mark={mark} act={act} /> });
  const warn = (label: string) => <StateIcon icon={TriangleAlert} tone="slow" label={label} />;
  if (!machine.unused) return row(<Fine />, t('parts.card_text'));
  if (!machine.driver) return row(warn(t('parts.card_unused')), t('parts.card_unused'));
  if (driver.state === State.Installing) return row(<span role="img" aria-label={t('parts.driver_running')} data-tip={t('parts.driver_running')} className="grid size-7 place-items-center text-info"><Spinner /></span>, t('parts.driver_running_text'));
  if (driver.state === State.Restart) return row(warn(t('parts.driver_restart')), t('parts.driver_restart_text'));
  if (driver.state === State.Blocked) return row(<StateIcon icon={CircleAlert} tone="bad" label={t('parts.driver_blocked')} />, t(driver.secure_boot ? 'parts.driver_blocked_secure' : 'parts.driver_blocked_text'));
  const old = machine.driver === 'old';
  const install = (label: string, icon?: LucideIcon) => driver.can_install && <Button size="sm" variant={icon ? 'secondary' : 'primary'} icon={icon} onClick={() => void driver.install()}>{label}</Button>;
  if (driver.state === State.Failed || driver.state === State.Refused) return row(<StateIcon icon={CircleAlert} tone="bad" label={t('parts.driver_failed')} />, t(driver.state === State.Refused ? 'parts.driver_refused_text' : 'parts.driver_failed_text'), install(t('download.retry'), RefreshCw));
  return row(warn(t(old ? 'parts.driver_old' : 'parts.driver_missing')), driver.can_install ? t(old ? 'parts.driver_old_text' : 'parts.driver_missing_text') : t('machine.unused_fix'), install(t(old ? 'parts.driver_update' : 'parts.driver_install')));
}

/** Only where the libraries are missing: nobody has to know of them otherwise. */
function VCRow({ state, size, done, why, install }: VC) {
  const row = (text: string, mark: ReactNode, act?: ReactNode, bar?: ReactNode) => <Row icon={Library} name={t('parts.vc')} text={text} mark={mark} act={act} bar={bar} />;
  const wait = <span role="img" aria-label={t('parts.vc_running')} data-tip={t('parts.vc_running')} className="grid size-7 place-items-center text-info"><Spinner /></span>;
  if (state === VCState.Fetching) return row(t('parts.vc_fetching', { done: formatBytes(done), total: formatBytes(size) }), wait, null, <div className="py-1.5"><ProgressBar label={t('parts.vc_running')} percent={Math.floor((done / size) * 100)} /></div>);
  if (state === VCState.Installing) return row(t('parts.vc_running_text'), wait);
  if (state === VCState.Restart) return row(t('parts.vc_restart_text'), <StateIcon icon={TriangleAlert} tone="slow" label={t('parts.driver_restart')} />);
  if (state === VCState.Failed || state === VCState.Refused) {
    const text = state === VCState.Refused ? t('parts.vc_refused_text') : why || t('parts.vc_failed_text');
    return row(text, <StateIcon icon={CircleAlert} tone="bad" label={t('parts.driver_failed')} />, <Button size="sm" icon={RefreshCw} onClick={() => void install()}>{t('download.retry')}</Button>);
  }
  return row(t('parts.vc_text'), <StateIcon icon={TriangleAlert} tone="slow" label={t('parts.vc_missing')} />, <Button size="sm" variant="primary" icon={Download} onClick={() => void install()}>{t('parts.vc_install', { size: formatBytes(size) })}</Button>);
}

function SoundRow({ now, why, fetch, stop }: ReturnType<typeof useFFmpeg>) {
  if (!now || now.ready) return <Row icon={AudioLines} tone="audio" name="FFmpeg" text={t('parts.sound_text')} mark={now ? <Fine /> : null} />;
  const { fetching, size, done } = now;
  if (fetching) {
    return (
      <Row
        icon={AudioLines}
        tone="audio"
        name={t('ffmpeg.fetching')}
        bar={<div className="py-1.5"><ProgressBar label={t('ffmpeg.fetching')} percent={done ? Math.floor((done / size) * 100) : null} /></div>}
        text={t('parts.sound_running', { done: formatBytes(done), total: formatBytes(size) })}
        mark={<IconButton icon={X} label={t('ffmpeg.stop')} onClick={stop} />}
      />
    );
  }
  const text = why || t(size ? 'parts.sound_missing' : 'ffmpeg.none');
  return (
    <Row
      icon={AudioLines}
      tone="audio"
      name="FFmpeg"
      text={text}
      mark={<StateIcon icon={Info} tone="locked" label={t(why ? 'parts.sound_failed' : 'parts.sound_later')} />}
      act={size > 0 && <Button size="sm" icon={why ? RefreshCw : Download} onClick={() => void fetch()}>{why ? t('parts.sound_again') : t('ffmpeg.fetch', { size: formatBytes(size) })}</Button>}
    />
  );
}

type RowProps = { icon: LucideIcon; tone?: 'plain' | 'audio'; name: string; text: string; mark: ReactNode; act?: ReactNode; bar?: ReactNode };

function Row({ icon: Icon, tone = 'plain', name, text, mark, act, bar }: RowProps) {
  return (
    <div className="flex min-w-0 items-center gap-3.5 border-t border-border px-4 py-3 first:border-t-0">
      <span className={cn('grid size-10 shrink-0 place-items-center rounded-xl', tone === 'audio' ? 'bg-cat-audio/12 text-cat-audio' : 'bg-surface-tertiary text-text-secondary')}><Icon className="size-5" aria-hidden /></span>
      <div className="min-w-0 flex-1">
        <b className="block font-semibold">{name}</b>
        {bar}
        <p className="text-[13px] text-text-secondary">{text}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">{act}{mark}</div>
    </div>
  );
}
