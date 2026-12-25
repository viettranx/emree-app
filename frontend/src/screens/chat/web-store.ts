import { ChatService } from '../../api/localai/internal/api';
import { WebState } from '../../api/localai/internal/workflows/chat';
import { unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import { without } from './keep-same';

/** What a conversation may do on the web: whether its globe is on, and the websites that were allowed only in it. */
export type WebHere = { on: boolean; sites: string[] };
type State = {
  /** '' is the new conversation, and only there when the person has chosen something for it. */
  chats: Record<string, WebHere>;
  /** The person has just switched the globe on, which is the moment to say what that means. */
  explaining: boolean;
};

/** Go keeps the rights and decides with them; here is only what the page draws. */
export class WebStore extends Store<State> {
  private newest = new Map<string, number>();
  private queue: Promise<unknown> = Promise.resolve();

  constructor() {
    super({ chats: {}, explaining: false });
  }

  /** Marks what was asked for before as outdated, and gives the number of this request. */
  private request(session: string): number {
    const mine = (this.newest.get(session) ?? 0) + 1;
    this.newest.set(session, mine);
    return mine;
  }

  private put(session: string, { on, sites }: WebHere) {
    this.set({ chats: { ...this.state.chats, [session]: { on, sites } } });
  }

  /** Without an answer the globe stays unknown and cannot be pressed. */
  load = async (session: string) => {
    if (!session) return;
    const mine = this.request(session);
    const web = await unwrap(ChatService.GetWeb(session), new WebState()).catch(() => null);
    if (web && mine === this.newest.get(session)) this.put(session, web);
  };

  onWeb = (web: WebState) => {
    this.request(web.session); // an older load would take it back
    this.put(web.session, web);
  };

  /** The globe as Go has to hear it with a message. One that is not known counts as off: nothing is allowed by accident. */
  isOn = async (session: string, inNew: boolean): Promise<boolean> => {
    if (!session) return this.state.chats['']?.on ?? inNew;
    if (!this.state.chats[session]) await this.load(session);
    return this.state.chats[session]?.on ?? false;
  };

  /** The new conversation has a name now. The next new one starts from the settings again. */
  begun = (session: string, on: boolean) => {
    const chats = without(this.state.chats, '');
    this.set({ chats: { ...chats, [session]: chats[session] ?? { on, sites: [] } } });
  };

  /** Switches the globe. Off also takes back every website that was allowed here. */
  turn = async (session: string, on: boolean) => {
    this.set({ explaining: on });
    this.request(session);
    this.put(session, { on, sites: on ? (this.state.chats[session]?.sites ?? []) : [] });
    if (!session) return;
    // One at a time: Go may otherwise finish two quick changes in the wrong order.
    const saving = this.queue.then(() => unwrap(ChatService.SetWeb(session, on), false));
    this.queue = saving.catch(() => undefined);
    try {
      await saving;
    } catch (error) {
      await this.load(session);
      throw error;
    }
  };

  closeSite = async (session: string, host: string) => {
    await unwrap(ChatService.ForgetSite(session, host), false);
    const here = this.state.chats[session];
    if (here) this.put(session, { ...here, sites: here.sites.filter((site) => site !== host) });
  };

  understood = () => this.set({ explaining: false });

  drop = (session: string) => {
    this.request(session);
    this.set({ chats: without(this.state.chats, session) });
  };
}
