import { Ban, Check, Clock, ShieldCheck, TriangleAlert } from 'lucide-react';
import { PrivacyService } from '../../api/localai/internal/api';
import { Purpose, type Entry } from '../../api/localai/internal/netgate';
import { Loading, LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { Empty } from '../../components/empty';
import { Note } from '../../components/note';
import { SettingRow } from '../../components/setting-row';
import { StateIcon } from '../../components/state-icon';
import { Switch } from '../../components/switch';
import { unwrap } from '../../lib/call';
import { formatBytes, formatMoment } from '../../lib/format';
import { useSettings } from '../../lib/settings-context';
import { t, type TextKey } from '../../lib/translate';
import { useCall } from '../../lib/use-call';

const loadLedger = () => unwrap<Entry[]>(PrivacyService.GetNetLedger(), []);

const PURPOSE: Record<Purpose, TextKey> = {
  [Purpose.$zero]: 'network.purpose_other',
  [Purpose.Update]: 'network.purpose_app_update',
  [Purpose.Catalogue]: 'network.purpose_catalogue',
  [Purpose.Model]: 'network.purpose_model_download',
  [Purpose.Tool]: 'network.purpose_tool_download',
  [Purpose.ModelSearch]: 'network.purpose_model_search',
  [Purpose.WebSearch]: 'network.purpose_web_search',
  [Purpose.WebRead]: 'network.purpose_web_read',
};

export function NetworkSection() {
  const { state: ledger, reload } = useCall(loadLedger);
  return (
    <>
      <OfflineSwitch />
      <Note tone="ok" icon={ShieldCheck} title={t('network.note_title')}>{t('network.note_text')}</Note>
      {ledger.status === 'loading' && <Loading />}
      {ledger.status === 'failed' && <LoadFailed message={ledger.message} onRetry={reload} />}
      {ledger.status === 'ready' &&
        (ledger.data.length === 0 ? (
          <Empty icon={ShieldCheck} title={t('network.empty_title')} text={t('network.empty_text')} />
        ) : (
          <LedgerTable entries={ledger.data} />
        ))}
    </>
  );
}

function OfflineSwitch() {
  const { state, save, reload } = useSettings();
  if (state.status === 'loading') return <Loading />;
  if (state.status === 'failed') return <LoadFailed message={state.message} onRetry={reload} />;
  return (
    <Card>
      <SettingRow title={t('network.offline_mode')} hint={t('network.offline_hint')}>
        <Switch
          label={t('network.offline_mode')}
          checked={state.data['network.offline_mode'] === true}
          onChange={(on) => void save('network.offline_mode', on)}
        />
      </SettingRow>
    </Card>
  );
}

const HEAD = 'whitespace-nowrap border-b border-border px-3 py-2 font-semibold text-text-secondary';
const CELL = 'border-b border-border px-3 py-2 align-middle';
const NUMBER = `${CELL} whitespace-nowrap text-right tabular-nums`;

function LedgerTable({ entries }: { entries: Entry[] }) {
  return (
    <div className="shrink-0 overflow-x-auto rounded-xl border border-border bg-surface-primary">
      <table className="w-full border-collapse text-[13px]">
        <thead>
          <tr>
            <th className={`${HEAD} text-left`}>{t('network.col_at')}</th>
            <th className={`${HEAD} text-left`}>{t('network.col_host')}</th>
            <th className={`${HEAD} text-left`}>{t('network.col_purpose')}</th>
            <th className={`${HEAD} text-right`}>{t('network.col_out')}</th>
            <th className={`${HEAD} text-right`}>{t('network.col_in')}</th>
            <th className={`${HEAD} text-left`}>{t('network.col_result')}</th>
          </tr>
        </thead>
        <tbody className="[&>tr:last-child>td]:border-b-0">
          {/* Entries have no id. The list is only ever replaced as a whole, so the position is a safe key. */}
          {entries.map((entry, index) => (
            <tr key={index}>
              <td className={`${CELL} whitespace-nowrap tabular-nums`}>{formatMoment(entry.at)}</td>
              <td className={`${CELL} [overflow-wrap:anywhere]`}>{entry.host}</td>
              <td className={`${CELL} whitespace-nowrap`}>{t(PURPOSE[entry.purpose] ?? 'network.purpose_other')}</td>
              <td className={NUMBER}>{formatBytes(entry.bytes_out)}</td>
              <td className={NUMBER}>{formatBytes(entry.bytes_in)}</td>
              <td className={CELL}><ResultIcon status={entry.status} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** status is a word from the gate, or the number the server answered with. */
function ResultIcon({ status }: { status: string }) {
  switch (status) {
    case 'offline':
      return <StateIcon icon={Ban} tone="slow" label={t('network.result_offline')} />;
    case 'refused':
      return <StateIcon icon={Ban} tone="bad" label={t('network.result_refused')} />;
    case 'sent':
      return <StateIcon icon={Clock} tone="info" label={t('network.result_sent')} />;
    case 'failed':
      return <StateIcon icon={TriangleAlert} tone="bad" label={t('network.result_failed')} />;
    default:
      return Number(status) < 400 ? (
        <StateIcon icon={Check} tone="ready" label={t('network.result_ok')} />
      ) : (
        <StateIcon icon={TriangleAlert} tone="bad" label={t('network.result_server_error', { code: status })} />
      );
  }
}
