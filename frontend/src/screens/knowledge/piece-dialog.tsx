import { ExternalLink } from 'lucide-react';
import { useRef } from 'react';
import { KnowledgeService } from '../../api/localai/internal/api';
import type { Hit } from '../../api/localai/internal/knowledge';
import { Button } from '../../components/button';
import { Dialog } from '../../components/dialog';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { markWords, readable } from './found-words';
import { MarkedText } from './marked-text';

type Props = { hit: Hit; /** What the person looked for, to be marked. */ search?: string; onClose: () => void };

/** The piece of a document that an answer rests on, word for word. */
export function PieceDialog({ hit: { source, name, place, text }, search = '', onClose }: Props) {
  const open = useRef<HTMLButtonElement>(null);
  const { busy, run } = useAction();
  return (
    <Dialog
      wide
      title={name}
      first={open}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('common.close')}</Button>
          <Button ref={open} variant="primary" icon={ExternalLink} loading={busy} onClick={() => void run(async () => void (await unwrap(KnowledgeService.Open(source), false)))}>{t('knowledge.open')}</Button>
        </>
      }
    >
      <p className="text-[13px]">{place ? t('knowledge.piece_at', { place }) : t('knowledge.piece')}</p>
      <blockquote className="rounded-xl border border-border bg-surface-primary px-4 py-3 leading-6 text-text-primary whitespace-pre-wrap [overflow-wrap:anywhere]">
        <MarkedText parts={markWords(readable(text), search)} />
      </blockquote>
    </Dialog>
  );
}
