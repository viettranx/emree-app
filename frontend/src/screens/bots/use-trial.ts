import { useCallback, useEffect, useRef, useState } from 'react';
import { BotsService, ChatService } from '../../api/localai/internal/api';
import type { Bot } from '../../api/localai/internal/bots';
import { Message, Turn } from '../../api/localai/internal/workflows/chat';
import { messageOf, unwrap } from '../../lib/call';
import { newTrialKey } from '../../lib/trial-key';
import { useAppEvent, type ChatDelta, type ChatStep } from '../../lib/use-app-event';
import { addPiece, addStep, type LiveAnswer } from '../chat/live-answer';

/** A question and its answer, which is null while it is being written. */
export type Exchange = { key: string; question: string; answer: Message | null };

const stopAnswer = (key: string) => void unwrap(ChatService.StopAnswer(key), false).catch(() => undefined);

/** A short conversation with an assistant that is not saved. Nothing of it is stored, and each answer comes from the draft as it is then. */
export function useTrial(bot: Bot) {
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [live, setLive] = useState<LiveAnswer | undefined>();
  const [refused, setRefused] = useState('');
  const running = useRef<string | null>(null);

  useAppEvent('chat.delta', useCallback((delta: ChatDelta) => {
    if (delta.session === running.current) setLive((before) => addPiece(before, delta).live);
  }, []));
  useAppEvent('chat.step', useCallback(({ session, seq, step }: ChatStep) => {
    if (session === running.current) setLive((before) => addStep(before, seq, step));
  }, []));
  useEffect(() => () => {
    if (running.current) stopAnswer(running.current);
    running.current = null;
  }, []);

  /** Answers whether the question was taken; when not, `refused` says why. */
  const ask = async (question: string): Promise<boolean> => {
    if (running.current) return false;
    const key = (running.current = newTrialKey());
    // A question that got no words back would leave two questions in a row, which models do not understand.
    const told = exchanges.flatMap(({ question: text, answer }) => (answer?.text ? [new Turn({ role: 'user', text }), new Turn({ role: 'assistant', text: answer.text })] : []));
    setRefused('');
    setLive(undefined);
    setExchanges((now) => [...now, { key, question, answer: null }]);
    let answer: Message | null = null;
    let why = '';
    try {
      answer = await unwrap(BotsService.TryBot(key, bot, [...told, new Turn({ role: 'user', text: question })]), new Message());
    } catch (error) {
      why = messageOf(error);
    }
    if (running.current !== key) return true; // cleared in the meantime
    running.current = null;
    setLive(undefined);
    setRefused(why);
    setExchanges((now) => now.flatMap((one) => (one.key !== key ? [one] : answer ? [{ ...one, answer }] : [])));
    return answer !== null;
  };

  const stop = () => running.current && stopAnswer(running.current);
  const clear = () => {
    stop();
    running.current = null;
    setExchanges([]);
    setLive(undefined);
    setRefused('');
  };
  return { exchanges, live, refused, writing: exchanges.at(-1)?.answer === null, ask, stop, clear };
}
