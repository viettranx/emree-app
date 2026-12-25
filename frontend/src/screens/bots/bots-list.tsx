import { FileUp, Plus } from 'lucide-react';
import { useEffect } from 'react';
import { BotsService } from '../../api/localai/internal/api';
import { Button } from '../../components/button';
import { Loading, LoadFailed } from '../../components/call-state';
import { useConfirm } from '../../components/confirm-dialog';
import { Segmented } from '../../components/segmented';
import { PagePanel } from '../../layout/page-panel';
import { unwrap } from '../../lib/call';
import { t } from '../../lib/translate';
import { useAction } from '../../lib/use-action';
import { BotAvatar } from './bot-avatar';
import { BotCard } from './bot-card';
import { useBots, useBotsStore } from './bots-context';
import type { BotsTab, BotsView } from './bots-view';
import { addressLine } from './character';
import { TemplateLibrary } from './template-library';

const TABS = [
  { value: 'bots', label: t('bots.tab_bots') },
  { value: 'templates', label: t('bots.tab_templates') },
] as const;

type Props = { tab: BotsTab; onShow: (view: BotsView) => void; onNewChat: () => void; onChatsGone: (sessions: string[]) => void };

export function BotsList({ tab, onShow, onNewChat, onChatsGone }: Props) {
  const store = useBotsStore();
  const list = useBots((state) => state[tab]);
  const confirm = useConfirm();
  const { busy, run } = useAction();
  // How many conversations each one has changes without an event.
  useEffect(() => void store.load(), [store]);

  const bring = () =>
    void run(async () => {
      const bot = await unwrap(BotsService.ImportBot(), null);
      if (!bot) return;
      const yes = await confirm({
        title: t('bots.import_title'),
        text: t('bots.import_text'),
        thing: {
          icon: <BotAvatar face={bot.avatar} size="md" />,
          title: bot.name,
          detail: [bot.about, addressLine(bot)].filter(Boolean).map((line) => <span key={line} className="block">{line}</span>),
        },
        confirmLabel: t('bots.import_ok'),
      });
      if (yes) onShow({ name: 'edit', start: bot });
    });

  return (
    <PagePanel
      focusTitle
      title={t('nav.bots')}
      subtitle={t('bots.subtitle')}
      actions={
        <>
          <Button variant="ghost" size="sm" icon={FileUp} loading={busy} onClick={bring}>{t('bots.import')}</Button>
          <Button variant="primary" size="sm" icon={Plus} onClick={() => onShow({ name: 'create', template: '' })}>{t('bots.create')}</Button>
        </>
      }
    >
      <Segmented label={t('bots.tabs')} options={TABS} value={tab} onChange={(to) => onShow({ name: 'list', tab: to })} />
      {list.status === 'loading' && <Loading />}
      {list.status === 'failed' && <LoadFailed message={list.message} onRetry={() => void store.load()} />}
      {list.status === 'ready' && (tab === 'bots' ? <Bots onShow={onShow} onNewChat={onNewChat} onChatsGone={onChatsGone} /> : <TemplateLibrary onShow={onShow} />)}
    </PagePanel>
  );
}

function Bots(rest: Omit<Props, 'tab'>) {
  const bots = useBots((state) => state.bots);
  if (bots.status !== 'ready') return null;
  return (
    <ul className="grid grid-cols-2 gap-3.5">
      {bots.data.map((bot) => <BotCard key={bot.id} bot={bot} {...rest} />)}
    </ul>
  );
}
