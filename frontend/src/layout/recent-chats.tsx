import { Hand, MessageSquare, Pencil, Search, Trash2, X } from 'lucide-react';
import { useRef, useState, type KeyboardEvent } from 'react';
import type { Session } from '../api/localai/internal/workflows/chat';
import { LoadFailed } from '../components/call-state';
import { useConfirm } from '../components/confirm-dialog';
import { IconButton } from '../components/icon-button';
import { Menu } from '../components/menu';
import { useToast } from '../components/toast';
import { messageOf } from '../lib/call';
import { cn, FOCUS } from '../lib/class-names';
import { formatTime } from '../lib/format';
import { plainText } from '../lib/plain-text';
import { t } from '../lib/translate';
import { BotAvatar } from '../screens/bots/bot-avatar';
import { useBot, useSeveralBots } from '../screens/bots/bots-context';
import { useChat, useChatStore } from '../screens/chat/chat-context';
import { waitingSession } from '../screens/chat/waiting-session';

type Props = { current: string | null; onOpen: (session: string) => void; onDeleted: (session: string) => void };

export function RecentChats({ current, onOpen, onDeleted }: Props) {
  const store = useChatStore();
  const sessions = useChat((state) => state.sessions);
  const running = useChat((state) => state.running);
  const waiting = useChat(waitingSession);
  const [query, setQuery] = useState<string | null>(null); // null: the search is closed
  const wanted = plainText(query?.trim() ?? '');
  const shown = sessions.status === 'ready' ? sessions.data.filter(({ title }) => plainText(title).includes(wanted)) : [];
  return (
    <section className="mt-4 flex min-h-0 flex-1 flex-col" aria-label={t('recent.title')}>
      <div className="flex h-8 shrink-0 items-center pl-2.5 pr-0.5">
        <h2 className="flex-1 text-caption font-medium text-text-muted">{t('recent.title')}</h2>
        <IconButton size="sm" icon={query === null ? Search : X} label={t(query === null ? 'recent.search' : 'recent.search_close')} onClick={() => setQuery(query === null ? '' : null)} />
      </div>
      {query !== null && (
        <label className="mb-1.5 flex h-9 shrink-0 items-center gap-2 rounded-[var(--radius-control)] border border-border bg-surface-primary px-2.5 focus-within:border-accent">
          <Search className="size-3.5 shrink-0 text-text-muted" aria-hidden />
          <input
            autoFocus
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => event.key === 'Escape' && setQuery(null)}
            placeholder={t('recent.search_placeholder')}
            aria-label={t('recent.search')}
            className="min-w-0 flex-1 bg-transparent text-[13px] outline-none placeholder:text-text-muted"
          />
        </label>
      )}
      <div className="-mr-1.5 flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto pr-1.5">
        {sessions.status === 'loading' && [1, 2, 3].map((n) => <div key={n} className="h-7 shrink-0 animate-pulse rounded-lg bg-text-muted/20" />)}
        {sessions.status === 'failed' && <LoadFailed message={sessions.message} onRetry={store.loadSessions} />}
        {sessions.status === 'ready' && shown.length === 0 && (
          <p className="px-2.5 pt-3 text-caption text-text-muted">{wanted ? t('recent.no_match', { query: query?.trim() ?? '' }) : t('recent.none')}</p>
        )}
        {shown.map((session) => (
          <SessionRow key={session.id} session={session} current={session.id === current} running={session.id === running} waits={session.id === waiting} onOpen={onOpen} onDeleted={onDeleted} />
        ))}
      </div>
    </section>
  );
}

type RowProps = { session: Session; current: boolean; running: boolean; waits: boolean } & Pick<Props, 'onOpen' | 'onDeleted'>;

function SessionRow({ session: { id, title, bot, updated_at }, current, running, waits, onOpen, onDeleted }: RowProps) {
  const store = useChatStore();
  const confirm = useConfirm();
  const toast = useToast();
  const [renaming, setRenaming] = useState(false);
  const { name, avatar } = useBot(bot);
  const several = useSeveralBots();

  const remove = async () => {
    const yes = await confirm({
      title: t('recent.delete_title'),
      text: t('recent.delete_text'),
      thing: { icon: MessageSquare, title, detail: formatTime(updated_at) },
      confirmLabel: t('recent.delete'),
      danger: true,
    });
    if (!yes) return;
    try {
      await store.remove(id);
      toast(t('recent.deleted'));
      onDeleted(id);
    } catch (error) {
      toast(messageOf(error), 'err');
    }
  };

  if (renaming) return <RenameField id={id} title={title} onClose={() => setRenaming(false)} />;
  return (
    <div className={cn('group/s relative flex shrink-0 items-center rounded-[10px] transition-colors', current ? 'bg-surface-tertiary' : 'hover:bg-surface-tertiary/70')}>
      <button
        type="button"
        onClick={() => onOpen(id)}
        aria-current={current ? 'page' : undefined}
        className={cn(
          'flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-[10px] px-2.5 py-1.5 text-left text-[13.5px] group-focus-within/s:pr-9 group-hover/s:pr-9 group-has-[[aria-expanded=true]]/s:pr-9',
          current ? 'font-medium text-text-primary' : 'text-text-secondary',
          FOCUS,
        )}
      >
        {several && <BotAvatar face={avatar} size="xs" />}
        <span title={[title, several && name, formatTime(updated_at)].filter(Boolean).join(' · ')} className={cn('min-w-0 flex-1 truncate', running && !waits && 'animate-text-shimmer')}>{title}</span>
        {waits && <span role="img" aria-label={t('step.ask_waits')} data-tip={t('step.ask_waits')} className="shrink-0 text-warning"><Hand className="size-3.5" aria-hidden /></span>}
      </button>
      <span className="absolute right-0 opacity-0 transition-opacity focus-within:opacity-100 has-[[aria-expanded=true]]:opacity-100 group-hover/s:opacity-100">
        <Menu
          size="sm"
          label={t('common.more', { name: title })}
          items={[
            { label: t('recent.rename'), icon: Pencil, onSelect: () => setRenaming(true) },
            { label: t('recent.delete'), icon: Trash2, onSelect: () => void remove(), separated: true },
          ]}
        />
      </span>
    </div>
  );
}

/** Enter or leaving the field saves, Escape does not. */
function RenameField({ id, title, onClose }: { id: string; title: string; onClose: () => void }) {
  const store = useChatStore();
  const toast = useToast();
  const [name, setName] = useState(title);
  const closed = useRef(false); // closing removes the field, which would count as leaving it

  const close = async (save: boolean) => {
    if (closed.current) return;
    closed.current = true;
    if (save && name.trim() && name.trim() !== title) {
      try {
        await store.rename(id, name);
        toast(t('recent.renamed'));
      } catch (error) {
        toast(messageOf(error), 'err');
      }
    }
    onClose();
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    if (event.key === 'Enter' || event.key === 'Escape') void close(event.key === 'Enter');
  };
  return (
    <input
      autoFocus
      onFocus={(event) => event.target.select()}
      value={name}
      onChange={(event) => setName(event.target.value)}
      onKeyDown={onKeyDown}
      onBlur={() => void close(true)}
      aria-label={t('recent.rename_label')}
      className="h-8 shrink-0 rounded-[10px] border border-accent bg-surface-primary px-2.5 text-[13.5px] text-text-primary outline-none"
    />
  );
}
