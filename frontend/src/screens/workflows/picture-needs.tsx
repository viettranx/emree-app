import { Cpu, Download, Lock } from 'lucide-react';
import { useContext } from 'react';
import type { PictureNeed } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Note } from '../../components/note';
import { Pill } from '../../components/pill';
import { formatBytes } from '../../lib/format';
import { OpenPictures } from '../../lib/open-models';
import { t } from '../../lib/translate';
import { RamAdvice } from '../fashion/ram-advice';
import { ModelLogo } from '../models/model-logo';
import { kindOfNode, type Manifests } from './graph';
import { useWorkflows } from './workflows-context';

/** The smallest graphics card and memory for each kind of pictures, as Go checks them. */
const LEAST: Record<string, { card: string; ram: string }> = { image_gen: { card: '8', ram: '16' } };
const leastOf = (need: string) => LEAST[need] ?? { card: '24', ram: '32' };

/** The kinds of pictures that some nodes make. */
export const needsOf = (types: string[], manifests: Manifests) => [...new Set(types.flatMap((type) => manifests[kindOfNode(type)]?.can.pictures || []))];

/** Those that cannot be made here yet, the ones that never will be first. */
export function useMissingNeeds(needs: string[]): PictureNeed[] {
  const known = useWorkflows((state) => state.pictures);
  return (known ?? []).filter(({ need, fits, pack }) => needs.includes(need) && !(pack.id && fits && pack.ready && pack.accepted)).sort((a, b) => Number(a.fits) - Number(b.fits));
}

const canNever = ({ fits, pack }: PictureNeed) => !pack.id || !fits;

export function NeedPill({ need }: { need: PictureNeed }) {
  if (!canNever(need)) return <Pill tone="info" icon={Download}>{t('flow.need_get')}</Pill>;
  return <Pill tone="locked" icon={Cpu}>{need.pack.id ? t('flow.need_card', { card: leastOf(need.need).card }) : t('flow.need_nowhere')}</Pill>;
}

/** What has to be there before a run. The models are fetched on the page of the pictures, which also shows how far they are. */
export function PictureNeedNotes({ missing }: { missing: PictureNeed[] }) {
  const open = useContext(OpenPictures);
  const [first] = missing;
  if (!first) return null;
  if (canNever(first)) return <Note tone="muted" icon={Lock} title={t('flow.need_locked_title')}>{first.pack.id ? t('flow.need_locked_text', leastOf(first.need)) : t('flow.need_nowhere_text')}</Note>;
  const large = missing.find(({ pack }) => pack.better_ram);
  const notes = missing.map(({ need, pack }) => (
    <Note
      key={need}
      tone="info"
      icon={Download}
      title={pack.ready ? t('flow.need_accept_title', { name: pack.name }) : t('flow.need_get_title', { name: pack.name, size: formatBytes(pack.size) })}
      action={<Button size="sm" variant="primary" onClick={() => open(need)}>{t(pack.ready ? 'flow.need_open_terms' : 'flow.need_open')}</Button>}
    >
      {t('flow.need_get_text')}
    </Note>
  ));
  return <>{notes}{large && <RamAdvice pack={large.pack} />}</>;
}

/** The model a node for pictures works with. */
export function PictureModel({ need }: { need: string }) {
  const [family, name] = need === 'image_gen' ? ['z-image', 'Z-Image Turbo'] : ['minimax', 'MiniMax H3'];
  return <span className="flex min-w-0 items-center gap-1.5 text-[12px] text-text-secondary"><ModelLogo family={family} size="xs" /><span className="truncate">{name}</span></span>;
}
