import { Eye, Sparkles } from 'lucide-react';
import { Button } from '../../../../components/button';
import { t } from '../../../../lib/translate';
import { useAssist, useAssistStore } from './assist-context';

/** Says why the canvas cannot be changed right now, and leads back to the assistant when its panel is closed. */
export function AssistStrip({ className }: { className: string }) {
  const store = useAssistStore();
  const live = useAssist((state) => state.live);
  const proposal = useAssist((state) => state.proposal);
  const open = useAssist((state) => state.open);
  if (!live && !proposal) return null;
  const left = proposal?.problems.filter((one) => !one.warning).length ?? 0;
  const removes = proposal?.changes.some(({ kind }) => kind === 'remove');
  const Icon = live ? Sparkles : Eye;
  return (
    <div role="status" className={`${className} min-h-11 border-accent/35 pr-3.5!`}>
      <Icon className={`size-4 shrink-0 text-accent ${live ? 'twinkle' : ''}`} aria-hidden />
      {live ? <span className="min-w-0">{t(live.draft ? 'assist.strip_works' : 'assist.strip_looks')}</span> : (
        <span className="min-w-0"><b className="font-semibold">{t('assist.strip_preview')}</b> · {left > 0 ? t('assist.strip_left', { n: String(left) }) : t(removes ? 'assist.strip_removed' : 'assist.strip_nothing')}</span>
      )}
      {!open && <Button size="sm" onClick={() => store.setOpen(true)}>{t('assist.open')}</Button>}
    </div>
  );
}
