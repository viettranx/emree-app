import { HardDrive } from 'lucide-react';
import { DataSizes, PrivacyService } from '../../api/localai/internal/api';
import { Loading, LoadFailed } from '../../components/call-state';
import { Card } from '../../components/card';
import { ListRow } from '../../components/list-row';
import { unwrap } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useCall } from '../../lib/use-call';
import { DataDelete } from './data-delete';
import { DataSupportFile } from './data-support-file';

const loadSizes = () => unwrap(PrivacyService.GetDataSizes(), new DataSizes());

export function DataSection() {
  const { state, reload } = useCall(loadSizes);
  return (
    <>
      {state.status === 'loading' && <Loading />}
      {state.status === 'failed' && <LoadFailed message={state.message} onRetry={reload} />}
      {state.status === 'ready' && (
        <>
          <Sizes sizes={state.data} />
          <Card>
            <ListRow icon={HardDrive} tone="accent" title={t('data.place')} detail={state.data.place} />
          </Card>
          <DataSupportFile place={state.data.place} />
        </>
      )}
      <DataDelete />
    </>
  );
}

const KINDS = ['models', 'recordings', 'results', 'pictures', 'database', 'logs', 'others'] as const;

function Sizes({ sizes }: { sizes: DataSizes }) {
  const kinds = KINDS.filter((kind) => sizes[kind] > 0).sort((a, b) => sizes[b] - sizes[a]);
  const [largest] = kinds;
  if (!largest) return <Card><p className="text-text-secondary">{t('data.nothing')}</p></Card>;
  return (
    <Card title={t('data.using', { size: formatBytes(sizes.total) })}>
      <ul className="flex flex-col gap-3">
        {kinds.map((kind) => (
          <li key={kind} className="grid grid-cols-[160px_1fr_72px] items-center gap-3">
            <span>{t(`data.kind_${kind}`)}</span>
            {/* Only a picture of the number beside it. The smallest kinds still get a visible dot. */}
            <span aria-hidden className="h-1.5 overflow-hidden rounded-full bg-surface-tertiary">
              <span className="block h-full min-w-1.5 rounded-full bg-accent" style={{ width: `${(sizes[kind] / sizes[largest]) * 100}%` }} />
            </span>
            <b className="text-right font-semibold tabular-nums">{formatBytes(sizes[kind])}</b>
          </li>
        ))}
      </ul>
    </Card>
  );
}
