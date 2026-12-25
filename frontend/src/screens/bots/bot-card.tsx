import { Box, Copy, Download, MessageCircle, RotateCcw, Star, Trash2, type LucideIcon } from 'lucide-react';
import { BotsService } from '../../api/localai/internal/api';
import { Bot } from '../../api/localai/internal/bots';
import { Button } from '../../components/button';
import { useConfirm } from '../../components/confirm-dialog';
import { Menu } from '../../components/menu';
import { useToast } from '../../components/toast';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { useChatStore } from '../chat/chat-context';
import { useModels } from '../models/models-context';
import { BotAvatar } from './bot-avatar';
import { useBot, useBotsStore } from './bots-context';
import { BUILT_IN } from './bots-store';
import type { BotsView } from './bots-view';
import { addressLine } from './character';

type Props = { bot: Bot; onShow: (view: BotsView) => void; onNewChat: () => void; onChatsGone: (sessions: string[]) => void };

export function BotCard({ bot, onShow, onNewChat, onChatsGone }: Props) {
  const { id, name, avatar, about, chats } = bot;
  const builtIn = id === BUILT_IN;
  const store = useBotsStore();
  const chatStore = useChatStore();
  const keeper = useBot(BUILT_IN).name;
  const confirm = useConfirm();
  const toast = useToast();
  const { busy, run } = useAction();
  const thing = { icon: <BotAvatar face={avatar} size="md" />, title: name, detail: about };

  const copy = () => void run(async () => void (await unwrap(BotsService.CopyBot(id), new Bot())), t('bots.copied', { name }));
  const save = () =>
    void run(async () => {
      const file = await unwrap(BotsService.ExportBot(id), '');
      if (file) toast(t('bots.exported', { name: file }));
    });
  const reset = async () => {
    const yes = await confirm({ title: t('bots.first_title'), text: t('bots.first_text'), thing, confirmLabel: t('bots.reset_ok'), danger: true });
    if (yes) await run(async () => void (await unwrap(BotsService.ResetBuiltIn(), new Bot())), t('bots.first_done'));
  };
  const remove = async () => {
    const answer = await confirm({
      title: t('bots.delete_title'),
      text: chats ? t('bots.delete_text', { n: String(chats), name: keeper }) : t('bots.delete_text_none'),
      thing,
      also: chats ? { label: t('bots.delete_keep'), checked: true } : undefined,
      confirmLabel: t('bots.delete_ok'),
      danger: true,
    });
    if (!answer) return;
    await run(async () => {
      const gone = answer.also ? [] : chatStore.sessionsWith(id);
      await unwrap(BotsService.DeleteBot(id, answer.also), false);
      chatStore.forget(gone);
      onChatsGone(gone);
    }, t('bots.deleted', { name }));
  };

  const again = { label: t('bots.copy'), icon: Copy, onSelect: copy };
  const items = builtIn
    ? [again, { label: t('bots.first'), icon: RotateCcw, onSelect: () => void reset() }]
    : [again, { label: t('bots.export'), icon: Download, onSelect: save }, { label: t('recent.delete'), icon: Trash2, onSelect: () => void remove(), separated: true }];

  return (
    <li aria-label={name} aria-busy={busy || undefined} className="flex min-w-0 flex-col gap-3 rounded-[var(--radius-panel)] border border-border bg-surface-primary p-4 shadow-[var(--shadow-1)] transition-colors hover:border-accent/30 dark:bg-surface-secondary">
      <div className="flex items-start gap-3">
        <BotAvatar face={avatar} size="md" />
        <div className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <h2 className="text-[14.5px] font-semibold">{name}</h2>
          {about && <p className="text-caption text-text-secondary">{about}</p>}
        </div>
        <Menu size="sm" label={t('common.more', { name })} items={items} />
      </div>
      <div className="mt-auto flex min-w-0 items-end gap-2.5">
        <Facts bot={bot} />
        <Button variant="ghost" size="sm" aria-label={t('bots.edit_name', { name })} onClick={() => onShow({ name: 'edit', start: bot })}>{t('bots.edit')}</Button>
        <Button size="sm" aria-label={t('bots.chat_name', { name })} onClick={() => { store.choose(id); onNewChat(); }}>{t('nav.chat')}</Button>
      </div>
    </li>
  );
}

/** How it speaks and which model it has, when that is not the usual. */
function Facts({ bot }: { bot: Bot }) {
  const model = useModels(({ view }) => (view.status === 'ready' ? view.data.models.find(({ id, installed }) => installed && id === bot.model)?.name : undefined));
  const address = addressLine(bot);
  return (
    <div className="flex min-h-8 min-w-0 flex-1 flex-col justify-center gap-1 text-[12.5px] leading-[18px] text-text-secondary">
      {bot.id === BUILT_IN && <Fact icon={Star}>{t('bots.built_in')}</Fact>}
      {address && <Fact icon={MessageCircle}>{address}</Fact>}
      {model && <Fact icon={Box}>{model}</Fact>}
    </div>
  );
}

function Fact({ icon: Icon, children }: { icon: LucideIcon; children: string }) {
  return (
    <span className="flex min-w-0 items-start gap-1.5">
      <Icon className="mt-0.5 size-3.5 shrink-0 text-text-muted" aria-hidden />
      <span className="min-w-0 [overflow-wrap:anywhere]">{children}</span>
    </span>
  );
}
