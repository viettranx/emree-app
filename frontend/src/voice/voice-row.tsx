import { Check, Send, X } from 'lucide-react';
import type { MouseEvent } from 'react';
import { IconButton } from '../components/icon-button';
import { Spinner } from '../components/spinner';
import { FOCUS } from '../lib/class-names';
import { t } from '../lib/translate';
import type { useDictation } from './use-dictation';
import { VoiceMeter } from './voice-meter';

/** Takes the place of the buttons under a text field while the person speaks. */
export function VoiceRow({ voice: { state, loading, meter, end } }: { voice: ReturnType<typeof useDictation> }) {
  // The text field keeps the focus, so that Enter and Escape work there.
  const stay = (event: MouseEvent) => event.preventDefault();
  const listening = state === 'listening';
  return (
    <>
      {listening ? (
        <VoiceMeter meter={meter} loading={loading} />
      ) : (
        <>
          <span className="grid size-9 shrink-0 place-items-center text-accent"><Spinner /></span>
          <span role="status" className="animate-text-shimmer min-w-0 flex-1 truncate text-[13px]">{t(state === 'opening' ? 'voice.opening' : loading ? 'voice.loading' : 'voice.finishing')}</span>
        </>
      )}
      <IconButton icon={X} label={t('voice.cancel')} onMouseDown={stay} onClick={() => end('cancel')} />
      {listening && (
        <>
          <IconButton icon={Check} label={t('voice.keep')} onMouseDown={stay} onClick={() => end('keep')} />
          <button
            type="button"
            onMouseDown={stay}
            onClick={() => end('send')}
            aria-label={t('voice.send')}
            data-tip={t('voice.send')}
            className={`grid size-9 shrink-0 cursor-pointer place-items-center rounded-xl bg-accent-fill text-on-accent transition-colors hover:bg-accent-fill-hover ${FOCUS}`}
          >
            <Send className="size-3.5" aria-hidden />
          </button>
        </>
      )}
    </>
  );
}
