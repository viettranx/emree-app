import { Send } from 'lucide-react';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';

export function SendButton({ disabled, onSend }: { disabled: boolean; onSend: () => void }) {
  return (
    <button
      type="button"
      onClick={onSend}
      disabled={disabled}
      aria-label={t('chat.send')}
      data-tip={t('chat.send')}
      className={`grid size-9 cursor-pointer place-items-center rounded-xl bg-accent-fill text-on-accent transition-colors hover:bg-accent-fill-hover disabled:cursor-not-allowed disabled:opacity-30 ${FOCUS}`}
    >
      <Send className="size-3.5" aria-hidden />
    </button>
  );
}

export function StopButton({ onStop }: { onStop: () => void }) {
  return (
    <button
      type="button"
      onClick={onStop}
      aria-label={t('chat.stop')}
      data-tip={t('chat.stop')}
      className={`relative grid size-9 cursor-pointer place-items-center rounded-full text-error transition-opacity hover:opacity-90 ${FOCUS}`}
    >
      <svg className="absolute size-8 animate-spin [animation-duration:1.5s]" viewBox="0 0 32 32" fill="none" aria-hidden>
        <circle cx="16" cy="16" r="14" stroke="currentColor" strokeWidth="2" className="text-error/20" />
        <path d="M16 2A14 14 0 0 1 30 16" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
      </svg>
      <span className="size-3.5 rounded-[3px] bg-current" />
    </button>
  );
}
