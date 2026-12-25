import { FileText, Languages, Lightbulb, PencilLine } from 'lucide-react';
import { FOCUS } from '../../lib/class-names';
import { t } from '../../lib/translate';
import type { Bot } from '../../api/localai/internal/bots';
import { BotAvatar } from '../bots/bot-avatar';
import { BUILT_IN } from '../bots/bots-store';
import { BotPicker } from './bot-picker';

const IDEAS = [
  { id: 'translate', icon: Languages },
  { id: 'summary', icon: FileText },
  { id: 'email', icon: PencilLine },
  { id: 'explain', icon: Lightbulb },
] as const;

/** A new conversation. An idea only starts the message; the person finishes and sends it. Without onIdea there is nothing to write in. */
export function ChatEmpty({ bot, web, onIdea }: { bot: Bot; /** It can also look on the web. */ web: boolean; onIdea?: (draft: string) => void }) {
  const own = bot.id !== BUILT_IN; // the one of the app greets for itself
  return (
    <div className="my-auto flex flex-col items-center text-center">
      <BotAvatar face={bot.avatar} size="lg" />
      <h2 className="mt-4 max-w-md text-[20px] font-semibold [overflow-wrap:anywhere]">{own ? bot.name : t('chat.empty_title')}</h2>
      <p className="mt-1.5 max-w-md text-text-secondary [overflow-wrap:anywhere]">{(own && bot.about) || t(web ? 'chat.empty_text_web' : 'chat.empty_text')}</p>
      <BotPicker value={bot.id} />
      {onIdea && <div className="mt-6 grid w-full grid-cols-2 gap-2">
        {IDEAS.map(({ id, icon: Icon }) => (
          <button
            key={id}
            type="button"
            onClick={() => onIdea(t(`chat.idea_${id}_draft`))}
            className={`group flex min-h-12 cursor-pointer items-center gap-2.5 rounded-[var(--radius-control)] border border-border bg-surface-secondary px-3 py-2 text-left text-[13px] font-medium transition-colors hover:border-accent/40 hover:bg-surface-tertiary ${FOCUS}`}
          >
            <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-surface-tertiary text-text-muted transition-colors group-hover:text-accent">
              <Icon className="size-3.5" aria-hidden />
            </span>
            <span className="min-w-0 flex-1">{t(`chat.idea_${id}`)}</span>
          </button>
        ))}
      </div>}
    </div>
  );
}
