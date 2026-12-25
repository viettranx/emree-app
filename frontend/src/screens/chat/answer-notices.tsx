import { Copy, HardDrive, Info, X } from 'lucide-react';
import { State } from '../../api/localai/internal/workflows/chat';
import { Button } from '../../components/button';
import { tellFailure } from '../../components/failure-card';
import { IconButton } from '../../components/icon-button';
import { Note } from '../../components/note';
import { t } from '../../lib/translate';
import { otherFailure } from './answer-outcome';
import { useChat, useChatStore } from './chat-context';

/** Says that a new attempt came to nothing and the answer above is the earlier one. */
export function KeptNotice({ session, withFiles }: { session: string; withFiles: boolean }) {
  const store = useChatStore();
  const kept = useChat((state) => state.kept[session]);
  if (!kept) return null;
  const reason = kept.state === State.Failed ? tellFailure(kept.code, t('chat.again'), otherFailure(kept.code, withFiles)) : null;
  return (
    <div role="status">
      <Note
        tone="muted"
        icon={Info}
        title={t(reason ? 'chat.kept_failed' : 'chat.kept_stopped')}
        action={<IconButton size="sm" icon={X} label={t('common.close')} onClick={() => store.hideKept(session)} />}
      >
        {reason && `${reason.title}. ${reason.text}`}
      </Note>
    </div>
  );
}

/** The answer is complete but only in memory, usually because the disk is full. Go saves it again before the next question. */
export function NotSavedNotice({ onCopy }: { onCopy: () => void }) {
  return (
    <Note tone="warn" icon={HardDrive} title={t('chat.not_saved_title')} action={<Button size="sm" icon={Copy} onClick={onCopy}>{t('chat.copy')}</Button>}>
      {t('chat.not_saved_text')}
    </Note>
  );
}
