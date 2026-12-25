import { Database, HardDrive, History, Info, Unplug, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { Note } from '../../components/note';
import { FullPage } from '../../layout/full-page';
import { t } from '../../lib/translate';

const ICONS: Record<string, LucideIcon> = { data_newer: History, data_missing: Unplug, disk_full: HardDrive };

type Props = { title: string; code?: string; message: string; hint?: string; action: ReactNode };

/** Shown when the app cannot work at all. */
export function ProblemScreen({ title, code = '', message, hint, action }: Props) {
  return (
    <FullPage icon={ICONS[code] ?? Database} tone="warn" title={title} text={message}>
      {hint && <p className="max-w-[62ch] text-[15px] leading-relaxed text-text-secondary">{hint}</p>}
      <Note tone="muted" icon={Info}>{t('problem.safe')}</Note>
      <div>{action}</div>
    </FullPage>
  );
}
