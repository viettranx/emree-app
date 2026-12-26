import { CircleCheck, Clock, Hourglass, Lock, MemoryStick } from 'lucide-react';
import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { tellFit } from './fit-text';

/** How a model runs here. One that cannot run says so even when it also cannot be fetched yet. */
export function FitIcon({ model: { fit, offered, installed } }: { model: Model }) {
  if (fit.status === Status.Locked) return <StateIcon icon={Lock} tone="locked" label={tellFit(fit)} />;
  if (!offered && !installed) return <StateIcon icon={Hourglass} tone="info" label={t('fit.checking')} />;
  if (fit.status === Status.Slow) return <StateIcon icon={Clock} tone="slow" label={tellFit(fit)} />;
  if (fit.expert_layers) return <StateIcon icon={MemoryStick} tone="info" label={tellFit(fit)} />;
  return <StateIcon icon={CircleCheck} tone="ready" label={tellFit(fit)} />;
}
