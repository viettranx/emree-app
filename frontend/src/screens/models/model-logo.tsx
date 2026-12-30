import { Box } from 'lucide-react';
import { BrandLogo, type BrandName } from '../../components/brand-logo';
import { cn } from '../../lib/class-names';
import { t, type TextKey } from '../../lib/translate';

/** Whose model it is, by the start of the family's name in the catalogue. SEA-LION is built on Qwen and has no mark of its own here. */
const MAKERS: [start: string, logo: BrandName, maker?: TextKey][] = [
  ['sea-lion', 'qwen', 'maker.sea_lion'],
  ['qwen', 'qwen', 'maker.qwen'],
  ['gemma', 'gemma', 'maker.gemma'],
  ['hy-mt', 'hunyuan', 'maker.hunyuan'],
  ['whisper', 'openai', 'maker.whisper'],
  ['tinyasr', 'telegram', 'maker.tinyasr'],
  ['nemotron', 'nvidia'],
  ['paddleocr', 'paddlepaddle', 'maker.paddle'],
  ['z-image', 'alibaba'],
  ['minimax', 'minimax'],
];
const find = (family: string) => MAKERS.find(([start]) => family.startsWith(start));

/** Empty for a family the app does not know yet. */
export function makerOf(family: string): string {
  const known = find(family);
  return known?.[2] ? t(known[2]) : '';
}

const PLATE = { xs: 'size-5 rounded-[5px]', md: 'size-12 rounded-[14px]' };
const MARK = { xs: 'size-3.5', md: 'size-7' };

type LogoProps = { family: string; round?: boolean; dim?: boolean; size?: keyof typeof PLATE };

/** A white plate, so that every mark reads the same in light and dark. */
export function ModelLogo({ family, round = false, dim = false, size = 'md' }: LogoProps) {
  const known = find(family);
  return (
    <span
      className={cn(
        'grid shrink-0 place-items-center overflow-hidden border border-black/10 bg-white text-[#16181b] shadow-sm',
        round ? 'size-[62%] rounded-full' : PLATE[size],
        dim && 'opacity-80',
      )}
    >
      {known ? <BrandLogo name={known[1]} className={round ? 'size-[56%]' : MARK[size]} /> : <Box className="size-1/2" aria-hidden />}
    </span>
  );
}
