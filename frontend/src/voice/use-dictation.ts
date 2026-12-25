import { useEffect, useRef, useState } from 'react';
import { VoiceService } from '../api/localai/internal/api';
import { messageOf, unwrap } from '../lib/call';
import { t } from '../lib/translate';
import { MicrophoneError, openMicrophone, type Microphone } from './microphone';
import { SpeechCutter, toBase64, type Heard } from './speech-cutter';

const GIVE_UP = 60_000; // nobody spoke for so long: the microphone must not stay open by mistake

const SOON = 200; // a model that is loaded already answers faster, and then nothing should flash

/** off → opening (the system may ask) → listening → finishing (the words are written) → off */
export type DictationState = 'off' | 'opening' | 'listening' | 'finishing';

/** send: the message goes out at once. keep: the words wait in the box. cancel: nothing is left of them. */
export type Ending = 'send' | 'keep' | 'cancel';

type Options = {
  /** Gets all the words once, when the person is done. `send` is false when something went wrong on the way. */
  onWords: (words: string, send: boolean) => void;
  onProblem: (message: string) => void;
};

/** Listens to the person and writes the words down when they are done. */
export function useDictation({ onWords, onProblem }: Options) {
  const [state, setState] = useState<DictationState>('off');
  const [loading, setLoading] = useState(false); // the model that hears; the person can speak meanwhile
  const run = useRef<{ end: (ending: Ending) => void } | null>(null);
  const meter = useRef<((heard: Heard) => void) | null>(null);
  const out = useRef({ onWords, onProblem });
  useEffect(() => {
    out.current = { onWords, onProblem };
  });
  useEffect(() => () => run.current?.end('cancel'), []);

  const start = async () => {
    if (run.current) return;
    let microphone: Microphone | null = null;
    let ending: Ending | null = null;
    let problem = '';
    const pressed = Date.now();
    let lastVoice = pressed;
    const said: string[] = [];

    // The model loads while the person begins to speak. Long speech is written piece by piece meanwhile.
    let queue: Promise<unknown> = Promise.resolve();
    const inTurn = (work: () => Promise<unknown>) => {
      queue = queue.then(async () => {
        if (problem || ending === 'cancel') return;
        try {
          await work();
        } catch (error) {
          problem = messageOf(error);
          mine.end('keep'); // what was written until now is not lost
        }
      });
    };
    const cutter = new SpeechCutter((piece) => {
      if (ending !== 'cancel') inTurn(async () => said.push(await unwrap(VoiceService.Hear(toBase64(piece)), '')));
    });

    const mine = {
      end: (how: Ending) => {
        if (how === 'cancel' && ending !== 'cancel' && ending !== null) {
          ending = 'cancel'; // changed their mind while the words were being written
          run.current = null;
          return setState('off');
        }
        if (ending) return;
        ending = how;
        microphone?.close();
        if (how === 'cancel') {
          run.current = null;
          return setState('off');
        }
        cutter.finish();
        setState('finishing');
        void settle();
      },
    };
    const settle = async () => {
      for (let seen: unknown; seen !== queue; ) await (seen = queue);
      if (ending === 'cancel') return;
      run.current = null;
      setState('off');
      const words = said.filter(Boolean).join(' ');
      if (problem) out.current.onProblem(problem);
      else if (!words) out.current.onProblem(t('voice.nothing'));
      if (words) out.current.onWords(words, ending === 'send' && !problem);
    };

    run.current = mine;
    setState('opening');
    try {
      microphone = await openMicrophone((frame) => {
        if (ending) return;
        const heard = cutter.push(frame);
        meter.current?.(heard);
        if (heard.voice) lastVoice = Date.now();
        else if (Date.now() - lastVoice > GIVE_UP) mine.end('keep');
      }, () => mine.end('keep'));
    } catch (error) {
      if (ending) return;
      ending = 'cancel';
      run.current = null;
      setState('off');
      return out.current.onProblem(error instanceof MicrophoneError ? t(error.text) : t('error.unexpected'));
    }
    if (ending) return microphone.close(); // given up while the system was asking
    const opened = Date.now() - pressed;
    lastVoice = Date.now();
    setState('listening');
    inTurn(async () => {
      const late = setTimeout(() => setLoading(true), SOON);
      try {
        await unwrap(VoiceService.Prepare(opened), false);
      } finally {
        clearTimeout(late);
        setLoading(false);
      }
    });
  };

  return { state, loading, meter, start: () => void start(), end: (how: Ending) => run.current?.end(how) };
}
