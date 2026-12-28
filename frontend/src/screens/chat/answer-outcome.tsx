import { CircleStop, PenLine, RotateCcw, Scissors } from 'lucide-react';
import { State, type Message } from '../../api/localai/internal/workflows/chat';
import { Button } from '../../components/button';
import { FailureCard } from '../../components/failure-card';
import { t } from '../../lib/translate';

/** For the reasons that only a chat has. */
export function otherFailure(code: string, withFiles: boolean) {
  if (code === 'too_long' && withFiles) return { title: t('chat.file_too_long_title'), text: t('chat.file_too_long_text'), again: false };
  if (code === 'too_long') return { title: t('chat.too_long_title'), text: t('chat.too_long_text'), again: false };
  return { title: t('chat.failed_title'), text: t('chat.failed_text') };
}

/** How an answer ended when it did not simply finish. onRetry and onContinue are left out for older answers. */
export function AnswerOutcome({ message, withFiles, onRetry, onContinue }: { message: Message; withFiles: boolean; onRetry?: () => void; onContinue?: () => void }) {
  const retry = onRetry && <Button size="sm" icon={RotateCcw} onClick={onRetry}>{t('chat.again')}</Button>;
  switch (message.state) {
    case State.Failed:
      return <FailureCard code={message.code} again={t('chat.again')} other={otherFailure(message.code, withFiles)}>{retry}</FailureCard>;
    case State.Stopped:
    case State.Cut: {
      const Icon = message.state === State.Cut ? Scissors : CircleStop;
      return (
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <span className="inline-flex items-center gap-1.5 text-[13px] text-text-secondary">
            <Icon className="size-3.5 shrink-0 text-idle" aria-hidden />
            {t(message.state === State.Cut ? 'chat.cut' : 'chat.stopped')}
          </span>
          {onContinue && message.text.trim() && <Button size="sm" icon={PenLine} onClick={onContinue}>{t('chat.continue')}</Button>}
          {retry}
        </div>
      );
    }
    default:
      return null;
  }
}
