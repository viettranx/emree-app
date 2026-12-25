import { StepState } from '../../api/localai/internal/agent';
import { State } from '../../api/localai/internal/workflows/chat';
import type { ChatState } from './chat-store';
import { mergeSteps } from './live-answer';

/** The conversation whose answer stands still until the person says yes or no to a change. */
export function waitingSession({ running, live, conversations }: ChatState): string | null {
  if (running === null) return null;
  const known = conversations[running];
  const last = known?.status === 'ready' ? known.data.at(-1) : undefined;
  const steps = mergeSteps(last?.state === State.Writing ? last.steps : [], live[running]?.steps);
  return steps.some(({ state }) => state === StepState.Waiting) ? running : null;
}
