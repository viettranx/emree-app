import { Cpu, HardDrive, MemoryStick, TriangleAlert, type LucideIcon } from 'lucide-react';
import type { Machine } from '../../api/localai/internal/models';
import { Note } from '../../components/note';
import { cn } from '../../lib/class-names';
import { formatBytes, formatCardMemory, formatMemory } from '../../lib/format';
import { t } from '../../lib/translate';
import { glowOf, MakerMark } from './maker-mark';
import { nameOf, tellUnused, tidy } from './unused-card';

/** What this machine is. A part that could not be read is left out. big is for the first start, where the maker's mark comes first. */
export function MachineCard({ machine, big = false, quiet = false }: { machine: Machine; big?: boolean; /** Something else on the page says what is wrong with the card. */ quiet?: boolean }) {
  const cpu = tidy(machine.cpu);
  const gpu = tidy(machine.gpu);
  const name = nameOf(machine);
  const glow = glowOf(machine);
  const unused = quiet ? null : tellUnused(machine);
  const facts = [cpu !== name && cpu, machine.system.trim()].filter(Boolean).join(' · ');
  const tiles: TileProps[] = [];
  if (gpu && machine.unified) tiles.push({ icon: Cpu, label: t('machine.gpu_memory'), value: t('machine.gpu_shared'), text: t('machine.gpu_shared_text') });
  else if (gpu && machine.gpu_memory > 0) tiles.push({ icon: Cpu, label: t('machine.gpu_memory'), value: formatCardMemory(machine.gpu_memory), text: t('machine.gpu_own') });
  if (machine.ram > 0) tiles.push({ icon: MemoryStick, label: t('machine.ram'), value: formatMemory(machine.ram, 0), text: t(gpu && !machine.unified ? 'machine.ram_text_gpu' : 'machine.ram_text') });
  if (machine.disk_free > 0) tiles.push({ icon: HardDrive, label: t('machine.disk'), value: t('machine.disk_value', { size: formatBytes(machine.disk_free) }), text: t('machine.disk_text') });
  return (
    <section aria-label={t('machine.title')} className="shrink-0 overflow-hidden rounded-[var(--radius-panel)] border border-border bg-surface-secondary shadow-[var(--shadow-1)]">
      <div
        className={cn('flex items-center gap-6', big ? 'px-6 py-8' : 'p-5')}
        style={glow ? { background: `radial-gradient(circle at ${big ? 118 : 90}px 50%, color-mix(in oklab, ${glow} 20%, transparent), transparent ${big ? 280 : 190}px)` } : undefined}
      >
        <div className={cn('grid shrink-0 place-items-center', big ? 'w-[190px]' : 'w-[140px]')}>
          <MakerMark machine={machine} size={big ? 'xl' : 'lg'} />
        </div>
        <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <p className="text-caption text-text-secondary">{t('machine.title')}</p>
          <h2 className={cn('font-semibold tracking-tight first-letter:uppercase', big ? 'text-[24px] leading-8' : 'text-[18px] leading-6')}>{name || t('machine.unknown')}</h2>
          {facts && <p className="mt-0.5 text-text-secondary">{facts}</p>}
          {!gpu && cpu && <p className="mt-0.5 text-caption text-text-muted">{t('machine.on_cpu')}</p>}
        </div>
      </div>
      {unused && (
        <div className="px-4 pb-4">
          <Note tone="warn" icon={TriangleAlert} title={unused.title}>{unused.text}</Note>
        </div>
      )}
      {tiles.length > 0 && (
        <div className="grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] gap-3 border-t border-border p-4">
          {tiles.map((tile) => <Tile key={tile.label} {...tile} />)}
        </div>
      )}
    </section>
  );
}

type TileProps = { icon: LucideIcon; label: string; value: string; text: string };

function Tile({ icon: Icon, label, value, text }: TileProps) {
  return (
    <div className="flex min-w-0 flex-col gap-2.5 rounded-xl border border-border bg-surface-primary p-3.5">
      <div className="flex items-center gap-2.5">
        <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-surface-tertiary text-text-secondary">
          <Icon className="size-4" aria-hidden />
        </span>
        <span className="min-w-0 flex-1 text-[13px] font-medium text-text-secondary">{label}</span>
      </div>
      <div>
        <b className="block text-[19px] font-semibold leading-7 tracking-tight">{value}</b>
        <p className="text-caption text-text-secondary">{text}</p>
      </div>
    </div>
  );
}
