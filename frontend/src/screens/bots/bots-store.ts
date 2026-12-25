import { BotsService } from '../../api/localai/internal/api';
import type { Bot, Template } from '../../api/localai/internal/bots';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';

/** The assistant that comes with the app. */
export const BUILT_IN = 'assistant';

export type BotsState = {
  bots: CallState<Bot[]>;
  templates: CallState<Template[]>;
  /** Who a new conversation begins with. Remembered while the app is open. */
  chosen: string;
};

/** Every assistant and template, above the pages. */
export class BotsStore extends Store<BotsState> {
  private newest = 0;

  constructor() {
    super({ bots: { status: 'loading' }, templates: { status: 'loading' }, chosen: BUILT_IN });
  }

  load = async () => {
    const mine = ++this.newest;
    const [bots, templates] = await Promise.all([
      settle(unwrap<Bot[]>(BotsService.ListBots(), [])),
      settle(unwrap<Template[]>(BotsService.ListTemplates(), [])),
    ]);
    if (mine === this.newest) this.set({ bots, templates });
  };

  choose = (chosen: string) => this.set({ chosen });
}

async function settle<T>(call: Promise<T>): Promise<CallState<T>> {
  try {
    return { status: 'ready', data: await call };
  } catch (error) {
    return { status: 'failed', message: messageOf(error) };
  }
}
