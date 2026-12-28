import { ChatService, type Attachment } from '../../api/localai/internal/api';
import { Started, State, type Message, type Session } from '../../api/localai/internal/workflows/chat';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import { isTrialKey } from '../../lib/trial-key';
import type { ChatChanged, ChatDelta, ChatStep, EngineState } from '../../lib/use-app-event';
import type { CallState } from '../../lib/use-call';
import { withFile, type Draft, type Pill } from './draft';
import { keepSame, without } from './keep-same';
import { addPiece, addStep, secondsSince, type LiveAnswer } from './live-answer';
import { WebStore } from './web-store';

/** How the last new attempt ended when the earlier answer had to be kept. Go does not store it. */
export type KeptAnswer = { state: string; code: string };

export type ChatState = {
  sessions: CallState<Session[]>;
  conversations: Record<string, CallState<Message[]>>;
  live: Record<string, LiveAnswer>;
  /** The conversation an answer is being written in. Go writes one at a time. */
  running: string | null;
  /** How long an answer was thought about. Go does not store it, so it is known only until the app closes. */
  seconds: Record<string, number>;
  kept: Record<string, KeptAnswer>;
  /** The draft a file is being chosen and read for. */
  picking: string | null;
  /** The model that was opened last, null while none is open. */
  engine: EngineState | null;
};

export const answerKey = (session: string, seq: number) => `${session}:${seq}`;

/**
 * Holds every conversation above the pages, so an answer goes on while the person looks elsewhere.
 * While an answer is being written, GetMessages gives its steps but no text: what has arrived lives only here.
 */
export class ChatStore extends Store<ChatState> {
  /** What is typed and not sent, by conversation; '' is the new one. Not part of the state: only the composer shows it. */
  readonly drafts = new Map<string, Draft>();
  /** What each conversation may do on the web. */
  readonly web = new WebStore();
  private shown = new Map<string, (pill: Pill, instead?: string) => void>();
  private picks = 0;
  private newest = new Map<string, number>();

  constructor() {
    super({ sessions: { status: 'loading' }, conversations: {}, live: {}, running: null, seconds: {}, kept: {}, picking: null, engine: null });
  }

  /** Marks what was asked for before as outdated, and gives the number of this request. */
  private request(what: string): number {
    const mine = (this.newest.get(what) ?? 0) + 1;
    this.newest.set(what, mine);
    return mine;
  }

  loadSessions = async () => {
    const mine = this.request('');
    let sessions: ChatState['sessions'];
    try {
      sessions = { status: 'ready', data: await unwrap<Session[]>(ChatService.ListSessions(), []) };
    } catch (error) {
      sessions = { status: 'failed', message: messageOf(error) };
    }
    if (mine === this.newest.get('')) this.set({ sessions });
  };

  load = async (session: string) => {
    const mine = this.request(session);
    if (this.state.conversations[session]?.status !== 'ready') this.setConversation(session, { status: 'loading' });
    let loaded: CallState<Message[]>;
    try {
      loaded = { status: 'ready', data: await unwrap<Message[]>(ChatService.GetMessages(session), []) };
    } catch (error) {
      loaded = { status: 'failed', message: messageOf(error) };
    }
    if (mine !== this.newest.get(session)) return;
    if (loaded.status === 'ready') loaded = { status: 'ready', data: keepSame(this.state.conversations[session], loaded.data) };
    if (loaded.status === 'ready') {
      const last = loaded.data.at(-1);
      if (last?.state === State.Writing) this.set({ running: session });
      else this.finish(session, last?.seq ?? 0);
    }
    this.setConversation(session, loaded);
  };

  private setConversation(session: string, conversation: CallState<Message[]>) {
    this.set({ conversations: { ...this.state.conversations, [session]: conversation } });
  }

  /**
   * Quietly forgets the running answer; the listeners hear of it together with the loaded text.
   * An answer after `upTo` is a newer one that the loaded messages do not know yet, so it stays.
   */
  private finish(session: string, upTo: number) {
    const live = this.state.live[session];
    if (live && live.seq > upTo) return;
    const took = live && (live.seconds ?? (live.thinkingSince === null ? null : secondsSince(live.thinkingSince)));
    this.state = {
      ...this.state,
      live: without(this.state.live, session),
      running: this.state.running === session ? null : this.state.running,
      // The thinking of an attempt that came to nothing does not belong to the earlier answer.
      seconds: live && took && !this.state.kept[session] ? { ...this.state.seconds, [answerKey(session, live.seq)]: took } : this.state.seconds,
    };
  }

  /** Pieces may come before SendMessage has answered, so they are kept whether or not the conversation is known yet. */
  onDelta = (delta: ChatDelta) => {
    const { session } = delta;
    if (isTrialKey(session)) return; // belongs to the page of an assistant
    const before = this.state.live[session];
    const { live: now, gap } = addPiece(before, delta);
    if (now === before) return;
    this.set({ live: { ...this.state.live, [session]: now }, running: session });
    if (gap) void this.load(session);
  };

  onStep = ({ session, seq, step }: ChatStep) => {
    if (isTrialKey(session)) return;
    this.set({ live: { ...this.state.live, [session]: addStep(this.state.live[session], seq, step) }, running: session });
  };

  onChanged = ({ session, state, code, kept }: ChatChanged) => {
    if (kept) this.set({ kept: { ...this.state.kept, [session]: { state, code } } });
    else this.hideKept(session);
    if (this.state.running === session) this.set({ running: null });
    void this.load(session);
  };

  /** Says how to put a file into the draft that is on screen. Returns how to end that. */
  showDraft = (session: string, insert: (pill: Pill, instead?: string) => void) => {
    this.shown.set(session, insert);
    return () => void this.shown.delete(session);
  };

  /** Lets the person choose a file for a draft, or another one in the place of `instead`. Reading it takes up to some seconds. */
  pick = async (session: string, instead?: string) => {
    if (this.state.picking !== null) return;
    this.set({ picking: session });
    try {
      this.put(session, await unwrap(ChatService.PickFile(), null), instead);
    } finally {
      this.set({ picking: null });
    }
  };

  /** Reads files that were dropped on the message box, one after another. One that cannot be read does not stop the others; tell says why. */
  take = async (session: string, tokens: string[], tell: (error: unknown) => void) => {
    if (this.state.picking !== null) return;
    this.set({ picking: session });
    for (const token of tokens) {
      try {
        this.put(session, await unwrap(ChatService.TakeFile(token), null));
      } catch (error) {
        tell(error);
      }
    }
    this.set({ picking: null });
  };

  private put(session: string, file: Attachment | null, instead?: string) {
    if (!file) return;
    const pill = { ...file, order: ++this.picks, gone: false };
    const insert = this.shown.get(session);
    if (insert) insert(pill, instead);
    else this.drafts.set(session, withFile(this.drafts.get(session) ?? [], pill, instead));
  }

  hideKept = (session: string) => {
    if (this.state.kept[session]) this.set({ kept: without(this.state.kept, session) });
  };

  onEngine = (engine: EngineState) => {
    if (engine.phase === 'starting' || engine.phase === 'ready') this.set({ engine });
    // The end of an older model may be told after the next one has begun.
    else if (this.state.engine?.model === engine.model) this.set({ engine: null });
  };

  /** Sends a message and answers with its conversation. The assistant and webInNew only count for a new one. Throws when Go refuses. */
  send = async (session: string, bot: string, text: string, think: boolean, webInNew: boolean, tokens: string[]): Promise<string> => {
    const web = await this.web.isOn(session, webInNew);
    const started = await unwrap(ChatService.SendMessage(session, bot, text, think, web, tokens), new Started());
    if (!session) this.web.begun(started.session, web);
    this.drafts.delete(session);
    this.hideKept(session);
    await Promise.all([this.load(started.session), this.loadSessions()]);
    return started.session;
  };

  retry = (session: string, think: boolean) => this.writeAgain(session, () => ChatService.RetryAnswer(session, think));

  /** Writes the last answer on. */
  goOn = (session: string) => this.writeAgain(session, () => ChatService.ContinueAnswer(session));

  private writeAgain = async (session: string, start: () => ReturnType<typeof ChatService.RetryAnswer>) => {
    this.request(session); // an older load would take the new pieces for a finished answer
    this.hideKept(session); // before the call: the new attempt can end before Go has answered
    await unwrap(start(), new Started());
    await this.load(session);
  };

  stop = async (session: string) => void (await unwrap(ChatService.StopAnswer(session), false));

  rename = async (session: string, title: string) => {
    await unwrap(ChatService.RenameSession(session, title), false);
    await this.loadSessions();
  };

  remove = async (session: string) => {
    await unwrap(ChatService.DeleteSession(session), false);
    this.forget([session]);
    await this.loadSessions();
  };

  sessionsWith = (bot: string): string[] => (this.state.sessions.status === 'ready' ? this.state.sessions.data.filter((session) => session.bot === bot).map(({ id }) => id) : []);

  /** Drops what is held of conversations that Go has deleted. */
  forget = (sessions: string[]) => {
    for (const session of sessions) {
      this.request(session);
      this.finish(session, Infinity);
      this.drafts.delete(session);
      this.hideKept(session);
      this.web.drop(session);
      this.set({ conversations: without(this.state.conversations, session) });
    }
  };
}
