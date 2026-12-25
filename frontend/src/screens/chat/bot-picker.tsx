import { RadioGroup } from '../../components/radio-group';
import { t } from '../../lib/translate';
import { BotAvatar } from '../bots/bot-avatar';
import { useBots, useBotsStore, useSeveralBots } from '../bots/bots-context';

/** Who a new conversation is with. There is nothing to choose with only one assistant. */
export function BotPicker({ value }: { value: string }) {
  const store = useBotsStore();
  const bots = useBots((state) => state.bots);
  if (!useSeveralBots() || bots.status !== 'ready') return null;
  return (
    <RadioGroup
      label={t('chat.choose_bot')}
      value={value}
      onChange={store.choose}
      className="mt-4 flex max-h-[124px] flex-wrap justify-center gap-1.5 overflow-y-auto p-1"
      optionClass="inline-flex h-9 max-w-60 items-center gap-2 rounded-full border border-border bg-surface-primary pl-1.5 pr-3 text-[13px] font-medium text-text-secondary transition-colors hover:border-text-muted hover:text-text-primary aria-checked:border-accent aria-checked:bg-accent/12 aria-checked:text-text-primary dark:bg-surface-secondary"
      options={bots.data.map(({ id, name, avatar }) => ({
        value: id,
        content: <><BotAvatar face={avatar} size="sm" /><span className="truncate" title={name}>{name}</span></>,
      }))}
    />
  );
}
