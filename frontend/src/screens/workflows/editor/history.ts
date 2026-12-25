/** What can be undone. `step` names a change that goes on, so that typing a sentence is one step. */
export type History<T> = { past: T[]; now: T; future: T[]; step: string };

const MOST = 100;

export const newHistory = <T,>(now: T): History<T> => ({ past: [], now, future: [], step: '' });

/** Notes a change. With the same non-empty step as the last one it belongs to that one. */
export function changed<T>(history: History<T>, next: T, step = ''): History<T> {
  if (next === history.now) return history;
  const goesOn = step !== '' && step === history.step;
  return { past: goesOn ? history.past : [...history.past, history.now].slice(-MOST), now: next, future: [], step };
}

export function undone<T>(history: History<T>): History<T> {
  const last = history.past.at(-1);
  return last === undefined ? history : { past: history.past.slice(0, -1), now: last, future: [history.now, ...history.future], step: '' };
}

export function redone<T>(history: History<T>): History<T> {
  const [next, ...future] = history.future;
  return next === undefined ? history : { past: [...history.past, history.now], now: next, future, step: '' };
}

/** Changes every version, for what is no work of the person: the number of the version that was stored. */
export const everywhere = <T,>(history: History<T>, edit: (one: T) => T): History<T> => ({ ...history, past: history.past.map(edit), now: edit(history.now), future: history.future.map(edit) });
