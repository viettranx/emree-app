import { Cpu } from 'lucide-react';
import type { Machine } from '../../api/localai/internal/models';
import { BrandLogo, type BrandName } from '../../components/brand-logo';

type Size = 'sm' | 'lg' | 'xl';

/** Makers' marks stand directly on the page. The heights differ so that they look equally big. */
const MARKS: Record<string, { name: BrandName; ink: string; glow: string } & Record<Size, string>> = {
  apple: { name: 'apple', ink: 'text-text-primary', glow: '#8b8f96', sm: 'size-4', lg: 'size-16', xl: 'size-28' },
  nvidia: { name: 'nvidia', ink: '', glow: '#76b900', sm: 'h-[15px] w-[22px]', lg: 'h-[55px] w-[82px]', xl: 'h-[100px] w-[150px]' },
  amd: { name: 'amd', ink: 'text-text-primary', glow: '#8b8f96', sm: 'h-[10px] w-[34px]', lg: 'h-[31px] w-[105px]', xl: 'h-[50px] w-[171px]' },
  intel: { name: 'intel', ink: 'text-[#0071c5] dark:text-[#3d9be9]', glow: '#0071c5', sm: 'h-[13px] w-[31px]', lg: 'h-[47px] w-[113px]', xl: 'h-[74px] w-[178px]' },
};

/** The maker of the graphics card, also of one that cannot be used yet, or of the processor when there is no card. */
function markOf({ vendor, gpu, unused, cpu }: Machine) {
  if (gpu || unused) return MARKS[vendor];
  return MARKS[/intel/i.test(cpu) ? 'intel' : /amd|ryzen/i.test(cpu) ? 'amd' : /apple/i.test(cpu) ? 'apple' : ''];
}

export function MakerMark({ machine, size }: { machine: Machine; size: Size }) {
  const mark = markOf(machine);
  if (mark) return <BrandLogo name={mark.name} className={`shrink-0 ${mark.ink} ${mark[size]}`} />;
  return <Cpu className={size === 'sm' ? 'size-3.5 shrink-0' : 'size-12 text-text-muted'} aria-hidden />;
}

/** The colour that shines behind a big mark, or undefined for an unknown maker. */
export const glowOf = (machine: Machine) => markOf(machine)?.glow;
