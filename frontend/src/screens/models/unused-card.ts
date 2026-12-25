import type { Machine } from '../../api/localai/internal/models';
import { t } from '../../lib/translate';

/** "Intel(R) Core(TM) i5" reads better without the signs. */
export const tidy = (name: string) => name.replace(/\((?:R|TM)\)/gi, '').replace(/\s+/g, ' ').trim();

/** What the machine is called after: its graphics card, also one that cannot be used yet, or else its processor. */
export const nameOf = ({ gpu, unused, cpu }: Machine) => tidy(gpu || unused || cpu);

/** A graphics card the app cannot use yet, what follows from that and what to do. Null when all is well. */
export function tellUnused({ unused, gpu }: Machine): { title: string; text: string } | null {
  const name = tidy(unused);
  if (!name) return null;
  const effect = gpu ? t('machine.unused_other', { gpu: tidy(gpu) }) : t('machine.unused_slow');
  return { title: t('machine.unused', { name }), text: `${effect} ${t('machine.unused_fix')}` };
}
