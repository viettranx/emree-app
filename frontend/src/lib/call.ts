import type { Result } from '../api/localai/internal/api';
import { t } from './translate';

/** CallError carries a message that can be shown as it is. */
export class CallError extends Error {
  constructor(readonly code: string, message: string) {
    super(message);
  }
}

/**
 * unwrap opens the answer of a Go call: its data, or a CallError.
 * Go sends null for an empty list, so `none` says what nothing looks like here.
 */
export async function unwrap<T>(call: PromiseLike<Result<T>>, none: T): Promise<T> {
  let answer: Result<T>;
  try {
    answer = await call;
  } catch {
    // The call never reached Go or broke on the way; the raw text is technical English.
    throw new CallError('unexpected', t('error.unexpected'));
  }
  if (!answer.ok && CLOSED.has(answer.error?.code ?? '')) checkDataState();
  if (!answer.ok) throw new CallError(answer.error?.code ?? 'unexpected', answer.error?.message_vi || t('error.unexpected'));
  return answer.data ?? none;
}

/** Codes that mean the whole app can no longer use its data, whatever call found out. */
const CLOSED = new Set(['data_deleted', 'not_ready']);

/** Sends "check" when the app has to ask again whether its data is open. */
export const dataState = new EventTarget();
export const checkDataState = () => dataState.dispatchEvent(new Event('check'));

export const messageOf = (error: unknown) => (error instanceof CallError ? error.message : t('error.unexpected'));
