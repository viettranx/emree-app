import { ArrowRight, Lock } from 'lucide-react';
import { use } from 'react';
import { Button } from '../../components/button';
import { cn } from '../../lib/class-names';
import { OpenModels } from '../../lib/open-models';
import { t } from '../../lib/translate';
import type { ChatBlock } from '../models/chat-ready';

/** Stands where the message is written, as long as there is nothing that could answer. */
export function ChatLocked({ why, narrow = false }: { why: NonNullable<ChatBlock>; narrow?: boolean }) {
  const openModels = use(OpenModels);
  return (
    <div className={cn('shrink-0', narrow ? 'p-3' : 'px-4 pb-4 pt-1')}>
      <section aria-label={t(`chat.locked_${why}`)} className={cn('mx-auto flex max-w-[660px] gap-3.5 rounded-[var(--radius-panel)] border border-border bg-surface-secondary p-4 shadow-[var(--shadow-1)]', narrow ? 'flex-col items-start' : 'items-center')}>
        <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-locked/12 text-locked"><Lock className="size-4" aria-hidden /></span>
        <div className="min-w-0 flex-1">
          <b className="block text-[14px] font-semibold">{t(`chat.locked_${why}`)}</b>
          <p className="text-[13px] leading-5 text-text-secondary">{t(`chat.locked_${why}_text`)}</p>
        </div>
        {why === 'model' && <Button variant="primary" icon={ArrowRight} onClick={openModels}>{t('chat.locked_go')}</Button>}
      </section>
    </div>
  );
}
