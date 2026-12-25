import { Bot, Box, Hand, House, Languages, LayoutDashboard, LibraryBig, MessageSquare, PanelLeftClose, PanelLeftOpen, Settings, SquarePen, Workflow, type LucideIcon } from 'lucide-react';
import { useState } from 'react';
import type { AppInfo } from '../api/localai/internal/api';
import { BrandMark } from '../components/brand-mark';
import { IconButton } from '../components/icon-button';
import { cn, FOCUS } from '../lib/class-names';
import { t } from '../lib/translate';
import { useMediaQuery } from '../lib/use-media-query';
import { useChat } from '../screens/chat/chat-context';
import { waitingSession } from '../screens/chat/waiting-session';
import { useWorkflows } from '../screens/workflows/workflows-context';
import { PANEL } from './page-panel';
import { RecentChats } from './recent-chats';

export type Place = 'start' | 'chat' | 'bots' | 'translate' | 'knowledge' | 'reports' | 'workflows' | 'models' | 'settings';
type Props = {
  info: AppInfo;
  place: Place;
  onGo: (place: Place) => void;
  /** The open conversation, null for a new one or another page. */
  session: string | null;
  onChat: (session: string | null) => void;
  onDeleted: (session: string) => void;
  /** The page needs the room, so the sidebar starts folded there. */
  narrow: boolean;
};

/** The one sidebar. It folds to icons, and starts folded in a narrow window so the page keeps its room. */
export function Sidebar({ info, place, onGo, session, onChat, onDeleted, narrow }: Props) {
  const wide = useMediaQuery('(min-width: 1180px)');
  const [chosen, setChosen] = useState<boolean | null>(null);
  const open = chosen ?? (wide && !narrow);
  const waiting = useChat(waitingSession);
  const asks = useWorkflows((state) => state.questions.length > 0);
  const mac = info.os === 'darwin'; // the window buttons lie on top of the sidebar there
  const fold = (
    <IconButton
      size="sm"
      icon={open ? PanelLeftClose : PanelLeftOpen}
      label={t(open ? 'nav.collapse' : 'nav.expand')}
      aria-expanded={open}
      onClick={() => setChosen(!open)}
    />
  );
  const row = (to: Place, icon: LucideIcon, label: string, waits = false) => (
    <NavRow icon={icon} label={label} open={open} current={place === to} waits={waits} onClick={() => onGo(to)} />
  );
  // An answer that waits for a yes must be found from every page, also while the list of chats is folded away.
  const chatRow = waiting === null
    ? row('chat', MessageSquare, t('nav.chat'))
    : <NavRow icon={MessageSquare} label={t('nav.chat')} open={open} current={place === 'chat'} waits onClick={() => onChat(waiting)} />;
  return (
    <aside className={cn(PANEL, 'shrink-0 pb-2.5', open ? 'w-[248px] px-2.5' : 'w-[68px] px-1.5')} aria-label={t('nav.sidebar')}>
      {open ? (
        <>
          {/* On a Mac the window buttons take the first line, so the name stands under them. */}
          {mac && <div className="window-drag flex h-10 shrink-0 items-end justify-end">{fold}</div>}
          <div className="window-drag flex h-12 shrink-0 items-center gap-2 pl-1">
            <BrandMark size="sm" />
            <span className="min-w-0 flex-1 truncate font-semibold" title={info.name}>{info.name}</span>
            {!mac && fold}
          </div>
        </>
      ) : (
        <div className={cn('window-drag grid shrink-0 place-items-center pb-2', mac ? 'pt-9' : 'pt-2.5')}>{fold}</div>
      )}
      <nav className="flex shrink-0 flex-col gap-0.5" aria-label={t('nav.main')}>
        {row('start', House, t('nav.start'))}
        <div className="relative">
          {chatRow}
          {open && (
            <span className="absolute inset-y-0 right-0.5 grid place-items-center">
              <IconButton size="sm" icon={SquarePen} label={t('chat.new')} onClick={() => onChat(null)} />
            </span>
          )}
        </div>
        {row('bots', Bot, t('nav.bots'))}
        {row('translate', Languages, t('nav.translate'))}
        {row('knowledge', LibraryBig, t('nav.knowledge'))}
        {row('reports', LayoutDashboard, t('nav.reports'))}
        {row('workflows', Workflow, t('nav.workflows'), asks)}
      </nav>
      {open ? <RecentChats current={session} onOpen={onChat} onDeleted={onDeleted} /> : <span className="flex-1" />}
      <nav className="mt-2 flex shrink-0 flex-col gap-0.5 border-t border-border pt-2" aria-label={t('nav.manage')}>
        {row('models', Box, t('nav.models'))}
        {row('settings', Settings, t('nav.settings'))}
      </nav>
    </aside>
  );
}

type RowProps = { icon: LucideIcon; label: string; open: boolean; current: boolean; /** The person is asked for something there. */ waits?: boolean; onClick: () => void };

function NavRow({ icon: Icon, label, open, current, waits = false, onClick }: RowProps) {
  return (
    <div className={cn('relative', !open && 'grid place-items-center')}>
      <button
        type="button"
        onClick={onClick}
        aria-current={current ? 'page' : undefined}
        aria-label={open ? undefined : waits ? `${label}. ${t('step.ask_waits')}` : label}
        data-tip={waits ? t('step.ask_waits') : open ? undefined : label}
        className={cn(
          'flex cursor-pointer items-center rounded-[10px] text-[14px] transition-colors duration-150',
          open ? 'h-9 w-full gap-3 px-2.5 text-left' : 'size-10 justify-center',
          current ? 'bg-accent/12 font-semibold text-accent' : 'font-medium text-text-secondary hover:bg-surface-tertiary hover:text-text-primary',
          FOCUS,
        )}
      >
        <Icon className="size-5 shrink-0" aria-hidden />
        {open && <span className="min-w-0 flex-1 truncate">{label}</span>}
        {waits && <WaitingMark className={open ? 'mr-7' : 'absolute -top-0.5 right-1.5'} />}
      </button>
    </div>
  );
}

function WaitingMark({ className }: { className: string }) {
  return (
    <span className={cn('grid size-5 shrink-0 place-items-center rounded-full bg-warning text-on-warning', className)}>
      <Hand className="size-3" aria-hidden />
      <span className="sr-only">{t('step.ask_waits')}</span>
    </span>
  );
}
