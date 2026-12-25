import { ChevronRight } from 'lucide-react';
import { useId, useState } from 'react';
import type { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { cn, FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { PromptDialog } from './prompt-dialog';

export function AdvancedPart({ bot }: { bot: Bot }) {
  const [open, setOpen] = useState(false);
  const [reading, setReading] = useState(false);
  const part = useId();
  return (
    <div>
      <button type="button" aria-expanded={open} aria-controls={open ? part : undefined} onClick={() => setOpen(!open)} className={cn('inline-flex cursor-pointer items-center gap-1.5 rounded py-1 text-[12.5px] font-medium text-text-secondary hover:text-text-primary', FOCUS)}>
        <ChevronRight className={cn('size-3 shrink-0 transition-transform duration-200', open && 'rotate-90')} aria-hidden />
        {t('models.advanced')}
      </button>
      {open && (
        <div id={part} className="mt-2 flex animate-overlay-in items-center gap-3 rounded-xl border border-border px-3.5 py-3">
          <span className="min-w-0 flex-1 text-caption text-text-secondary">{t('prompt.about')}</span>
          <Button size="sm" onClick={() => setReading(true)}>{t('prompt.open')}</Button>
        </div>
      )}
      {reading && <PromptDialog bot={bot} onClose={() => setReading(false)} />}
    </div>
  );
}
