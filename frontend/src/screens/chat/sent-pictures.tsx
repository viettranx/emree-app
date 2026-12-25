import { useEffect, useState } from 'react';
import { ChatService } from '../../api/localai/internal/api';
import type { Message } from '../../api/localai/internal/workflows/chat';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';

/** The pictures of a sent message. The place is kept while they load, so nothing below moves. */
export function SentPictures({ session, message }: { session: string; message: Message }) {
  const pictures = (message.files ?? []).flatMap((file, n) => (file.is_picture ? [{ name: file.name, n }] : []));
  if (pictures.length === 0) return null;
  return (
    <div className="flex max-w-[80%] flex-wrap justify-end gap-1.5">
      {pictures.map(({ name, n }) => <Picture key={n} session={session} seq={message.seq} n={n} name={name} />)}
    </div>
  );
}

function Picture({ session, seq, n, name }: { session: string; seq: number; n: number; name: string }) {
  const [src, setSrc] = useState('');
  useEffect(() => {
    let gone = false;
    // Without the picture its name in the sentence still says what was sent.
    void unwrap(ChatService.GetPicture(session, seq, n), '').then((data) => !gone && setSrc(data), () => undefined);
    return () => {
      gone = true;
    };
  }, [session, seq, n]);
  return (
    <div className="h-52 min-w-24 max-w-full overflow-hidden rounded-xl border border-border bg-surface-tertiary shadow-sm">
      {src && <img src={src} alt={t('file.picture', { name })} className="h-full max-w-full object-contain" />}
    </div>
  );
}
