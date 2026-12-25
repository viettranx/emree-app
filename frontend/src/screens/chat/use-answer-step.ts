import { useCallback } from 'react';
import type { Answer } from '../../api/localai/internal/agent';
import { ChatService } from '../../api/localai/internal/api';
import { useToast } from '../../components/toast';
import { messageOf, unwrap } from '../../lib/call';
import { t } from '../../lib/translate';

/** Answers a step that waits. The same reply then goes on by itself. */
export type OnAllow = (seq: number, n: number, answer: Answer) => Promise<void>;

/** The same for a conversation and for the trial of an assistant, whose key stands for the conversation. */
export function useAnswerStep() {
  const toast = useToast();
  // Stable: it reaches every answer of a conversation.
  return useCallback(async (session: string, seq: number, n: number, answer: Answer) => {
    try {
      if (!(await unwrap(ChatService.AnswerStep(session, seq, n, answer), false))) toast(t('step.late'), 'err');
    } catch (error) {
      toast(messageOf(error), 'err');
    }
  }, [toast]);
}
