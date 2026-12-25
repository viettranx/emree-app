import { MemoryStick } from 'lucide-react';
import type { FashionPack } from '../../api/localai/internal/api';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';

/** Says that these models work better with more memory than the computer has. Nothing when it has enough. */
export function RamAdvice({ pack }: { pack: FashionPack }) {
  if (!pack.better_ram) return null;
  return <Note tone="warn" icon={MemoryStick} title={t('fashion.better_ram_title', { ram: String(pack.better_ram) })}>{t('fashion.better_ram_text')}</Note>;
}
