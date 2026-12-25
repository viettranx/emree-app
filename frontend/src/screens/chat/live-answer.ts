import type { Step } from '../../api/localai/internal/agent';
import type { ChatDelta } from '../../lib/use-app-event';

/** The answer that is being written, as far as it has arrived. Text and thinking are what came after the last step. */
export type LiveAnswer = {
  seq: number;
  n: number;
  text: string;
  thinking: string;
  thinkingSince: number | null;
  seconds: number | null;
  steps: Step[];
  /** The tool whose request is being written now, or empty. */
  calling: string;
};

const MISSING = ' … ';
const begin = (seq: number): LiveAnswer => ({ seq, n: 0, text: '', thinking: '', thinkingSince: null, seconds: null, steps: [], calling: '' });
export const secondsSince = (from: number) => Math.max(1, Math.round((Date.now() - from) / 1000));

/** Puts a piece behind what is there. gap: pieces in between were lost. */
export function addPiece(before: LiveAnswer | undefined, { seq, n, text, thinking, calling }: ChatDelta): { live: LiveAnswer; gap: boolean } {
  // The first piece begins a new attempt, unless only a step came before it.
  const goesOn = before?.seq === seq && (n !== 1 || before.n === 0);
  const live: LiveAnswer = goesOn ? { ...before } : begin(seq);
  if (before && n <= live.n) return { live: before, gap: false };
  const gap = n !== live.n + 1;
  live.n = n;
  live.calling = calling;
  // What was lost comes back with the finished text; until then the hole is shown as one.
  const lost = gap ? MISSING : '';
  if (thinking) {
    live.thinkingSince ??= Date.now();
    live.thinking += (text ? '' : lost) + thinking;
  }
  if (text) {
    if (live.thinkingSince !== null) live.seconds ??= secondsSince(live.thinkingSince);
    live.text += lost + text;
  }
  return { live, gap };
}

/** Takes in a step. What was written before a new one is part of it, so the live text begins again. */
export function addStep(before: LiveAnswer | undefined, seq: number, step: Step): LiveAnswer {
  const live = before?.seq === seq ? before : begin(seq);
  const known = live.steps.some(({ n }) => n === step.n);
  const steps = mergeSteps(live.steps, [step]);
  return known ? { ...live, steps } : { ...begin(seq), n: live.n, steps };
}

/** The steps in their order. What an event told is newer than what was loaded. */
export function mergeSteps(loaded: Step[], told: Step[] = []): Step[] {
  if (!told.length) return loaded;
  return [...loaded.filter(({ n }) => !told.some((step) => step.n === n)), ...told].sort((a, b) => a.n - b.n);
}
