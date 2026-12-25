import { Brain, Gauge, type LucideIcon } from 'lucide-react';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { useChat } from './chat-context';

/** Says that the model runs with less than was asked for. What is only being tried is not told yet. */
export function EngineNotice() {
  const engine = useChat((state) => state.engine);
  if (engine?.phase !== 'ready' || !engine.reduced) return null;
  return (
    <>
      {engine.window < engine.wanted && <Tag icon={Brain} label={t('chat.less_memory')} tip={t('chat.less_memory_tip')} />}
      {engine.cpu_only && <Tag icon={Gauge} label={t('chat.slower')} tip={t('chat.slower_tip')} />}
    </>
  );
}

function Tag({ icon: Icon, label, tip }: { icon: LucideIcon; label: string; tip: string }) {
  return (
    <span
      role="note"
      aria-label={label}
      tabIndex={0}
      data-tip={tip}
      aria-description={tip}
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full border border-warning/40 bg-warning/10 px-2.5 py-1 text-[12px] font-medium text-text-primary ${FOCUS}`}
    >
      <Icon className="size-3.5 text-warning" aria-hidden />
      {/* In a narrow window the icon and its tooltip are enough; the title needs the room. */}
      <span className="max-[1100px]:hidden">{label}</span>
    </span>
  );
}
