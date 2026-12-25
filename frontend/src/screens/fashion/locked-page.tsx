import { Check, Info, Lock, X } from 'lucide-react';
import type { FashionView } from '../../api/localai/internal/api';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { Pill } from '../../components/pill';
import { t } from '../../lib/translate';

/** Why this machine or this build cannot make the pictures. */
export function LockedPage({ view }: { view: FashionView }) {
  if (view.card && view.ram) return <Note tone="muted" icon={Info} title={t('fashion.no_engine_title')}>{t('fashion.no_engine_text')}</Note>;
  return (
    <Card title={t('fashion.locked_title')} icon={Lock}>
      <div className="flex flex-wrap gap-2">
        <Pill icon={view.card ? Check : X} tone={view.card ? 'ready' : 'locked'}>{t('fashion.need_card')}</Pill>
        <Pill icon={view.ram ? Check : X} tone={view.ram ? 'ready' : 'locked'}>{t('fashion.need_ram')}</Pill>
      </div>
      <p className="mt-3 text-[13px] text-text-secondary">{t('fashion.locked_text')}</p>
    </Card>
  );
}
