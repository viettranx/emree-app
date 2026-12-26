import { Status } from '../../api/localai/internal/fit';
import type { Model } from '../../api/localai/internal/models';
import type { Role } from './model-actions';

const first = (levels: Model[], ...wanted: ((model: Model) => boolean)[]) => wanted.map((test) => levels.find(test)).find(Boolean);

/** The level a family card shows: what is going on first, then what is on the machine, then what the app would take. */
export function mainLevel(levels: Model[], role: Role, isMoving: (model: Model) => boolean): Model {
  const found = first(
    levels,
    isMoving,
    (model) => model.used_for.includes(role),
    (model) => model.installed && !model.broken,
    (model) => model.best_for.includes(role),
    (model) => model.fit.status === Status.Ready && !model.fit.expert_layers && model.offered && !model.broken,
    (model) => model.fit.status === Status.Ready && model.offered && !model.broken,
    (model) => model.fit.status !== Status.Locked && model.offered && !model.broken,
    (model) => model.fit.status !== Status.Locked,
    (model) => levels.every(({ fit }) => model.fit.need <= fit.need), // nothing runs here: the one that asks for the least
  );
  if (!found) throw new Error('a family has at least one level');
  return found;
}

/** "Q4" is enough where there is little room. */
export const shortLevel = (quant: string) => /Q\d+/.exec(quant)?.[0] ?? quant;

export type Families = { suggested: Model[] | null; others: Model[][] };

/** The model of the chat that is made for translating as well and does it now: no other download is needed. */
export const chatThatTranslates = (models: Model[]) => models.find(({ roles, used_for }) => used_for.includes('translate') && roles.includes('translate') && roles.includes('chat'));

/** Puts the levels of a family together. What is on the machine comes first, what cannot run here comes last. */
export function familiesFor(models: Model[], role: Role): Families {
  const families = new Map<string, Model[]>();
  for (const model of models) {
    if (!model.roles.includes(role)) continue;
    families.set(model.family, [...(families.get(model.family) ?? []), model]);
  }
  const all = [...families.values()];
  const enough = role === 'translate' && chatThatTranslates(models);
  const suggested = enough ? null : (all.find((levels) => levels.some((model) => model.best_for.includes(role))) ?? null);
  const rank = (levels: Model[]) => (levels.some((model) => model.installed) ? 0 : levels.every((model) => model.fit.status === Status.Locked) ? 2 : 1);
  return { suggested, others: all.filter((levels) => levels !== suggested).sort((a, b) => rank(a) - rank(b)) };
}
