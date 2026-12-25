import { Download, Globe, ShieldCheck, WifiOff } from 'lucide-react';
import type { ReactNode } from 'react';
import { cn, FOCUS, TONE } from '../lib/class-names';
import { t } from '../lib/translate';
import { MakerMark } from '../screens/models/maker-mark';
import { useModels, useRunningDownload } from '../screens/models/models-context';
import { nameOf } from '../screens/models/unused-card';

type Props = { offlineMode?: boolean; /** Said when an assistant may use the web, or does. */ web?: string; onOpen?: () => void; end?: ReactNode };

/** Always says whether anything can leave this machine. onOpen is left out when there is no network page to show. */
export function PrivacyFooter({ offlineMode = false, web, onOpen, end }: Props) {
  const Icon = offlineMode ? WifiOff : web ? Globe : ShieldCheck;
  return (
    <Footer onOpen={onOpen} end={end}>
      <Icon className={cn('size-3.5 shrink-0', offlineMode ? TONE.info : web ? TONE.accent : TONE.ok)} aria-hidden />
      <span className="truncate">{offlineMode ? t('privacy.offline_mode') : (web ?? t('privacy.local'))}</span>
    </Footer>
  );
}

/** The same line, which says so while a download uses the network: "offline" would not be true then. */
export function LiveFooter({ onOpenModels, version, ...rest }: Omit<Props, 'end'> & { onOpenModels?: () => void; version?: ReactNode }) {
  const percent = useRunningDownload();
  const machine = <>{version}<MachineTag onOpen={onOpenModels} /></>;
  if (percent === null) return <PrivacyFooter {...rest} end={machine} />;
  return (
    <Footer onOpen={onOpenModels} end={machine}>
      <Download className={cn('size-3.5 shrink-0', TONE.info)} aria-hidden />
      <span className="truncate tabular-nums">{percent < 0 ? t('download.footer_unknown') : t('download.footer', { percent: String(percent) })}</span>
    </Footer>
  );
}

/** The card or chip of this machine, in the same corner on every page. */
function MachineTag({ onOpen }: { onOpen?: () => void }) {
  const machine = useModels(({ view }) => (view.status === 'ready' ? view.data.machine : null));
  const name = machine && nameOf(machine);
  if (!name) return null;
  const content = <><MakerMark machine={machine} size="sm" /><span className="truncate">{name}</span></>;
  return onOpen ? <button type="button" onClick={onOpen} data-tip={t('machine.title')} className={cn(ROW, 'cursor-pointer hover:text-text-primary', FOCUS)}>{content}</button> : <span className={ROW}>{content}</span>;
}

const ROW = 'inline-flex min-w-0 items-center gap-1.5 rounded';

function Footer({ onOpen, end, children }: { onOpen?: () => void; end?: ReactNode; children: ReactNode }) {
  return (
    <footer className="flex h-8 shrink-0 items-center gap-4 whitespace-nowrap px-5 pb-1.5 text-[12.5px] text-text-secondary">
      {onOpen ? <button type="button" onClick={onOpen} className={cn(ROW, 'cursor-pointer hover:text-text-primary', FOCUS)}>{children}</button> : <span className={ROW}>{children}</span>}
      <span className="flex-1" />
      {end}
    </footer>
  );
}
