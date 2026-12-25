import type { View } from '../../api/localai/internal/models';
import { useModels } from './models-context';

/** Why nobody can chat now. Null when it works, and also while the answer is not known yet: Go refuses by itself then. */
export type ChatBlock = 'model' | 'engine' | null;

export const hasChatModel = ({ models }: View) => models.some((model) => model.installed && !model.broken && model.roles.includes('chat'));

export function useChatBlock(): ChatBlock {
  return useModels(({ view }) => {
    if (view.status !== 'ready') return null;
    if (!hasChatModel(view.data)) return 'model';
    return view.data.engine_ready ? null : 'engine';
  });
}
