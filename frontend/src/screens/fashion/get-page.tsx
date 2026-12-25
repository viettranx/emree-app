import { Check, Download, FileText, Images, Package } from 'lucide-react';
import { useState } from 'react';
import type { FashionPack } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Checkbox } from '../../components/checkbox';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useFashionStore } from './fashion-context';
import { onDisk } from './fashion-store';
import { PackState, usePackBusy } from './pack-state';
import { Panel } from './panel';
import { RamAdvice } from './ram-advice';
import { Points, TermsText } from './terms';

/** The app keeps this much of the disk free. */
const SPARE = 2e9;
const POINTS = [t('fashion.pack_point_1'), t('fashion.pack_point_2'), t('fashion.pack_point_3')];

/** The engine and its models are fetched once, after the person has accepted the terms. */
export function GetPage({ pack, kept, onBack }: { pack: FashionPack; /** There are pictures from before. */ kept: boolean; onBack: () => void }) {
  const store = useFashionStore();
  const { busy, run } = useAction();
  const [agreed, setAgreed] = useState(pack.accepted);
  const asking = !usePackBusy(pack);
  const get = () => void run(store.fetch);
  return (
    <Panel
      onBack={onBack}
      say={asking ? (pack.ready ? t('fashion.terms_title') : t('fashion.pack_room', { size: formatBytes(onDisk(pack) + SPARE) })) : undefined}
      buttons={<Button variant="primary" icon={pack.ready ? Check : Download} disabled={busy || !agreed} onClick={get}>{pack.ready ? t('fashion.pack_accept') : t('fashion.pack_get', { size: formatBytes(pack.size) })}</Button>}
    >
      <Card title={t('fashion.pack_title')} icon={Package}>
        <p className="mb-2 text-[13px] text-text-secondary">{t('fashion.pack_text')}</p>
        <Points lines={POINTS} />
        {kept && <div className="mt-3"><Button size="sm" icon={Images} onClick={() => store.browse(true)}>{t('fashion.pack_browse')}</Button></div>}
      </Card>
      <RamAdvice pack={pack} />
      <PackState pack={pack} title={t('fashion.pack_title')} busy={busy} onAgain={get} />
      {asking && (
        <Card title={t('fashion.terms_title')} icon={FileText}>
          <TermsText />
          <Checkbox label={t('fashion.terms_agree')} checked={agreed} onChange={setAgreed} />
        </Card>
      )}
    </Panel>
  );
}
