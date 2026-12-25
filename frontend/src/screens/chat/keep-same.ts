import type { Message } from '../../api/localai/internal/workflows/chat';
import type { CallState } from '../../lib/use-call';

/** Messages that did not change stay the same object, so a long chat is not drawn again after every answer. */
export function keepSame(before: CallState<Message[]> | undefined, now: Message[]): Message[] {
  if (before?.status !== 'ready') return now;
  return now.map((message, i) => {
    const old = before.data[i];
    return old && JSON.stringify(old) === JSON.stringify(message) ? old : message;
  });
}

export function without<T>(record: Record<string, T>, key: string): Record<string, T> {
  const { [key]: _gone, ...rest } = record;
  return rest;
}
