import { Cpu, Gpu, MemoryStick, type LucideIcon } from 'lucide-react';
import { use, useEffect, useState } from 'react';
import { ModelsService } from '../../api/localai/internal/api';
import { Load } from '../../api/localai/internal/hardware';
import type { Message } from '../../api/localai/internal/workflows/chat';
import { unwrap } from '../../lib/call';
import { cn, FOCUS } from '../../lib/class-names';
import { formatCount } from '../../lib/count-letters';
import { OpenModels } from '../../lib/open-models';
import { t } from '../../lib/translate';
import { shortLevel } from '../models/families';
import { ModelLogo } from '../models/model-logo';
import { useModels } from '../models/models-context';
import { useChat } from './chat-context';

const EVERY = 3000;
const NEARLY_FULL = 85;

/** The end of the header: the model with its compression, and much quieter how full its context is and how busy the machine is. */
export function ChatStatus({ messages, wanted }: { messages: Message[] | undefined; /** The assistant's own model, empty for the usual one. */ wanted: string }) {
  const openModels = use(OpenModels);
  const model = useModels(({ view }) => {
    const here = view.status === 'ready' ? view.data.models.filter(({ installed, broken }) => installed && !broken) : [];
    // Like Go: a wanted model that is gone, or cannot chat, is replaced by the usual one.
    return here.find(({ id, roles }) => id === wanted && roles.includes('chat')) ?? here.find(({ used_for }) => used_for.includes('chat'));
  });
  // What the engine was really opened with counts more than what was planned.
  const opened = useChat(({ engine }) => (engine?.phase === 'ready' && engine.model === model?.id ? engine.window : 0));
  if (!model) return null;
  const size = opened || model.fit.context;
  const last = messages?.findLast(({ tokens_in }) => tokens_in > 0);
  const used = last ? last.tokens_in + last.tokens_out : 0;
  return (
    <div className="flex shrink-0 items-center gap-3">
      <button type="button" onClick={openModels} data-tip={t('chat.model_tip', { name: model.name, quant: model.quant })} className={cn('inline-flex cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-lg px-1.5 py-1 text-[13px] font-medium hover:bg-surface-tertiary', FOCUS)}>
        <ModelLogo family={model.family} size="xs" />
        {model.name}
        <span className="text-[12px] font-normal text-text-muted">{shortLevel(model.quant)}</span>
      </button>
      <div data-small className="flex items-center gap-2 text-[11px] tabular-nums text-text-muted">
        {size > 0 && <Context used={used} size={size} />}
        <MachineLoad />
      </div>
    </div>
  );
}

function Context({ used, size }: { used: number; size: number }) {
  const percent = Math.min(100, Math.round((used / size) * 100));
  const window = `${Math.round(size / 1024)}k`;
  const tip = used ? t('chat.context_tip', { used: formatCount(used), window: formatCount(size) }) : t('chat.context_empty_tip', { window: formatCount(size) });
  return (
    <span data-tip={tip} aria-description={tip} className="inline-flex items-center gap-1 whitespace-nowrap">
      <svg viewBox="0 0 16 16" className="size-3 shrink-0 -rotate-90" fill="none" strokeWidth="2.5" aria-hidden>
        <circle cx="8" cy="8" r="6.5" className="stroke-text-muted/35" />
        {percent > 0 && <circle cx="8" cy="8" r="6.5" pathLength="100" strokeDasharray={`${percent} 100`} className={percent >= NEARLY_FULL ? 'stroke-warning' : 'stroke-accent'} />}
      </svg>
      {used ? `${percent}%` : window}
    </span>
  );
}

const PARTS = [['cpu', Cpu], ['gpu', Gpu], ['ram', MemoryStick]] as const satisfies [keyof Load, LucideIcon][];

/** Asks only while the window can be seen. What this machine does not tell is left out. */
function MachineLoad() {
  const [load, setLoad] = useState<Load | null>(null);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    let gone = false;
    const ask = async () => {
      // Without an answer the last figures stay; nobody needs to be told.
      const now = document.hidden ? null : await unwrap(ModelsService.GetLoad(), new Load()).catch(() => null);
      if (gone) return;
      if (now) setLoad(now);
      timer = setTimeout(() => void ask(), EVERY);
    };
    void ask();
    return () => {
      gone = true;
      clearTimeout(timer);
    };
  }, []);
  if (!load) return null;
  return PARTS.map(([part, Icon]) => load[part] >= 0 && (
    <span key={part} data-tip={t(`chat.load_${part}`, { n: String(load[part]) })} className="inline-flex items-center gap-1">
      <Icon className={cn('size-3 shrink-0', load[part] >= 90 && 'text-warning')} aria-hidden />
      {load[part]}%
    </span>
  ));
}
