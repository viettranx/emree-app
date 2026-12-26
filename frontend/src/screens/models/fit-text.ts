import { Status, type Lowest, type Reason, type Result } from '../../api/localai/internal/fit';
import { formatDuration, formatMemory } from '../../lib/format';
import { t } from '../../lib/translate';

/** tellReason turns one reason with its values into a sentence. */
export function tellReason({ code, values = {} }: Reason): string {
  const memory = (name: string) => formatMemory(values[name] ?? 0);
  switch (code) {
    case 'memory_too_small':
      return t('fit.memory_too_small', { need: memory('need'), usable: memory('usable') });
    case 'memory_in_use':
      return t('fit.memory_in_use', { missing: memory('missing') });
    case 'tight':
      return t('fit.tight', { left: memory('left') });
    case 'reading_slow':
      return t('fit.reading_slow', { seconds: formatDuration(values.seconds ?? 0) });
    case 'output_slow':
      return t('fit.output_slow', { speed: String(Math.max(1, Math.round(values.tokens_per_s ?? 0))) });
    case 'experts_in_ram':
      return t('fit.experts_in_ram', { size: memory('size') });
    case 'memory_unknown':
    case 'context_over_model_limit':
    case 'trial_failed':
    case 'runs_on_cpu':
    case 'vision_on_cpu':
      return t(`fit.${code}`);
    default:
      return t('fit.unknown');
  }
}

/** lowestMachines writes "Mac 24 GB hoặc card đồ hoạ 16 GB". Empty when no machine on sale would do. */
export function lowestMachines({ mac, gpu, ram }: Lowest): string {
  const all = [mac && t('fit.mac', { n: String(mac) }), gpu && t('fit.gpu', { n: String(gpu) }), ram && t('fit.ram', { n: String(ram) })].filter((one) => !!one);
  const last = all.pop() ?? '';
  return all.length ? t('fit.or', { first: all.join(', '), last: String(last) }) : String(last);
}

/** What a machine must have to run a locked model, or null when a bigger machine is not the answer. */
export function tellLowest({ status, lowest }: Result): string | null {
  if (status !== Status.Locked || !lowest) return null;
  const machines = lowestMachines(lowest);
  return machines ? t('fit.need', { machines }) : t('fit.none');
}

/** tellFit explains how a model runs on this machine, in full sentences. */
export function tellFit(fit: Result): string {
  const { status, reasons, lowest } = fit;
  const head = t(status === Status.Locked ? 'fit.locked' : status === Status.Slow ? 'fit.slow' : fit.expert_layers ? 'fit.partly' : 'fit.ready');
  const machines = lowest ? lowestMachines(lowest) : '';
  const need = tellLowest(fit);
  return [
    `${head}.`,
    ...(reasons ?? []).map(tellReason),
    need && `${need}.`,
    status === Status.Slow && machines && t('fit.faster', { machines }),
  ].filter(Boolean).join(' ');
}
