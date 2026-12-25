import { Code, State, type Progress } from '../../api/localai/internal/downloads';
import { formatBytes, formatDuration } from '../../lib/format';
import { t, type TextKey } from '../../lib/translate';

type Told = { title: TextKey; text: TextKey };

const STATES: Record<Exclude<State, State.$zero | State.Failed | State.Cancelled>, Told> = {
  [State.Queued]: { title: 'download.queued', text: 'download.queued_text' },
  [State.Running]: { title: 'download.running', text: 'download.running_text' },
  [State.Waiting]: { title: 'download.waiting', text: 'download.waiting_text' },
  [State.Checking]: { title: 'download.checking', text: 'download.checking_text' },
  [State.Paused]: { title: 'download.paused', text: 'download.paused_text' },
  [State.Importing]: { title: 'download.importing', text: 'download.importing_text' },
  [State.Done]: { title: 'download.done', text: 'download.done_text' },
};

const FAILED: Record<Exclude<Code, Code.$zero>, TextKey> = {
  [Code.Offline]: 'download.why_offline',
  [Code.NoNetwork]: 'download.why_no_network',
  [Code.ServerBusy]: 'download.why_server_busy',
  [Code.NotFound]: 'download.why_not_found',
  [Code.SourceRefused]: 'download.why_source_refused',
  [Code.DiskFull]: 'download.why_disk_full',
  [Code.HashMismatch]: 'download.why_hash_mismatch',
  [Code.FolderMissing]: 'download.why_folder_missing',
  [Code.CannotWrite]: 'download.why_cannot_write',
  [Code.NotListed]: 'download.why_not_in_catalogue',
};

/** While it waits the app goes on by itself, so the person is not asked to do anything. */
const WAITING: Partial<Record<Code, TextKey>> = {
  [Code.NoNetwork]: 'download.wait_no_network',
  [Code.ServerBusy]: 'download.wait_server_busy',
};

/** tellDownload says in words what a download is doing and what the person can do. */
export function tellDownload({ state, code }: Progress): { title: string; text: string } {
  if (state === State.Failed || state === State.Cancelled || state === State.$zero) {
    return { title: t('download.failed'), text: t((code && FAILED[code]) || 'download.why_other') };
  }
  const told = STATES[state];
  return { title: t(told.title), text: t((state === State.Waiting && code && WAITING[code]) || told.text) };
}

/** null while the whole size is unknown. */
export function percentOf({ bytes_done, bytes_total }: Progress): number | null {
  return bytes_total > 0 ? Math.min(100, Math.floor((bytes_done / bytes_total) * 100)) : null;
}

/** downloadFacts lists what is known: how much, how fast, how long. The time only when the speed is known. */
export function downloadFacts({ state, bytes_done, bytes_total, speed }: Progress): string[] {
  if (bytes_total <= 0) return [];
  const facts = [t('download.amount', { done: formatBytes(bytes_done), total: formatBytes(bytes_total) })];
  if (state === State.Running && speed > 0) {
    const seconds = (bytes_total - bytes_done) / speed;
    facts.push(t('download.speed', { speed: formatBytes(speed) }));
    facts.push(t('download.left', { time: seconds < 60 ? t('time.under_minute') : formatDuration(seconds) }));
  }
  return facts;
}
