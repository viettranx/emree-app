import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';

export type Starters = { best: Model | undefined; shown: Model[]; all: Model[] };

/** The same list with a model that brings its own engine in the place of its usual form. */
export function withFast({ best, shown, all }: Starters, fast: Model): Starters {
  const swap = (models: Model[]) => models.map((model) => (model.family === fast.family ? fast : model));
  const list = swap(shown);
  return { best: best && fast, shown: list.includes(fast) ? list : [...list, fast], all: swap(all) };
}

const locked = ({ fit }: Model) => fit.status === Status.Locked;
const bySize = (models: Model[]) => [...models].sort((a, b) => a.size - b.size);

/**
 * The models for the first start, small to large: the lightest, the best one below the suggestion, the suggestion itself,
 * one that is heavier but still runs, and the two next ones that are too much for this machine. The list from Go has the best first.
 */
export function startersOf(models: Model[]): Starters {
  const all = models.filter((model) => model.starter && model.offered && model.roles.includes('chat'));
  const best = all.find((model) => model.best_for.includes('chat'));
  const runs = all.filter((model) => !locked(model));
  const top = best?.size ?? 0;
  const lighter = runs.filter((model) => model !== best && model.size < top);
  const lightest = bySize(lighter)[0];
  const next = lighter.find((model) => model !== lightest);
  const heavier = runs.find((model) => model !== best && model.size >= top);
  const chosen = new Set([lightest, next, best, heavier, ...bySize(all.filter(locked)).slice(0, 2)]);
  return { best, shown: bySize(all.filter((model) => chosen.has(model))), all: bySize(all) };
}
