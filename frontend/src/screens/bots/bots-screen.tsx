import { BotEditor } from './bot-editor';
import { BotsList } from './bots-list';
import { BOTS_LIST, TEMPLATES_LIST, type BotsView } from './bots-view';
import { CreateBot } from './create-bot';
import { TemplateEditor } from './template-editor';

type Props = {
  view: BotsView;
  /** Goes there at once. What may lose work asks first, through the leave guard. */
  onShow: (view: BotsView) => void;
  /** Opens a new conversation with the chosen assistant. */
  onNewChat: () => void;
  onBackToChat: () => void;
  onChatsGone: (sessions: string[]) => void;
};

export function BotsScreen({ view, onShow, onNewChat, onBackToChat, onChatsGone }: Props) {
  switch (view.name) {
    case 'list':
      return <BotsList tab={view.tab} onShow={onShow} onNewChat={onNewChat} onChatsGone={onChatsGone} />;
    case 'create':
      return <CreateBot first={view.template} onShow={onShow} />;
    case 'edit':
      return <BotEditor start={view.start} onClose={view.fromChat ? onBackToChat : () => onShow(BOTS_LIST)} />;
    case 'template':
      return <TemplateEditor start={view.start} onClose={() => onShow(TEMPLATES_LIST)} />;
  }
}
