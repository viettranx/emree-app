import { ChevronRight, Cpu, Sparkles } from 'lucide-react';
import { useEffect, useState } from 'react';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useChat } from './chat-context';

const PILL = 'relative inline-flex min-h-8 max-w-full items-center gap-2 rounded-full border px-3 py-1 text-[13px] font-medium shadow-sm';
const RUNNING = 'run-ring border-transparent';

/** Shown from sending until the first piece arrives. Opening a model first can take from seconds to minutes. */
export function WaitingPill({ label = t('chat.preparing') }: { label?: string }) {
  const loading = useChat((state) => state.engine?.phase === 'starting');
  const Icon = loading ? Cpu : Sparkles;
  return (
    <div role="status" className={cn(PILL, RUNNING, 'w-fit')}>
      <Icon className="twinkle size-3.5 shrink-0 text-accent" aria-hidden />
      <span className="animate-text-shimmer min-w-0">{loading ? t('chat.loading_model') : label}</span>
    </div>
  );
}

type ThinkingProps = { text: string; since: number | null; seconds: number | null };

/** The bot's thinking: one pill that stays folded until the person opens it. `since` is set while it thinks. */
export function ThinkingPill({ text, since, seconds }: ThinkingProps) {
  const live = since !== null;
  return (
    <details className="think min-w-0 max-w-full">
      <summary
        className={cn(
          PILL,
          'cursor-pointer transition-colors',
          live ? RUNNING : 'border-border bg-surface-secondary/70 text-text-secondary hover:bg-surface-tertiary hover:text-text-primary',
          FOCUS,
        )}
      >
        <Sparkles className={cn('size-3.5 shrink-0', live ? 'twinkle text-accent' : 'text-text-muted')} aria-hidden />
        <span className={cn(live && 'animate-text-shimmer')}>{t(live ? 'chat.thinking' : 'chat.thought')}</span>
        {live ? <Seconds since={since} /> : seconds !== null && <SecondsText n={seconds} />}
        <ChevronRight className="think-arrow size-3 shrink-0 text-text-muted" aria-hidden />
      </summary>
      {/* Reversed while it grows, which keeps the newest line in view without a script. */}
      <div className={cn('mt-2 flex max-h-80 max-w-[600px] overflow-y-auto border-l-2 border-accent/35 pl-3.5', live ? 'flex-col-reverse' : 'flex-col')}>
        <p className="text-wrap whitespace-pre-wrap text-[13px] leading-relaxed text-text-secondary [overflow-wrap:anywhere]">{text}</p>
      </div>
    </details>
  );
}

function Seconds({ since }: { since: number }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return <SecondsText n={Math.max(1, Math.round((now - since) / 1000))} />;
}

const SecondsText = ({ n }: { n: number }) => <span className="font-normal tabular-nums text-text-secondary">{t('chat.seconds', { n: String(n) })}</span>;
