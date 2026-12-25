import * as ReportsService from '../../../api/localai/internal/api/reportsservice';
import { Change as AnyChange } from '../../../api/localai/internal/report';
import { messageOf, unwrap } from '../../../lib/call';
import { Store } from '../../../lib/store';
import type { ReportAssistant } from '../../../lib/use-app-event';
import { must } from '../../workflows/workflows-store';
import type { Block, Card, Change, Draft, Page } from '../report-api';
import { tellWhy } from '../report-text';
import type { SessionStore } from '../session-store';

export type DraftState = {
  draft: Draft;
  /** The part whose controls are shown. */
  chosen: string;
  page: Page | null;
  /** Why the page could not be made. */
  failed: string | null;
  asking: boolean;
  /** What the person asked last, while it is worked on or its answer waits. */
  asked: string;
  /** What the assistant said when it changed nothing. */
  said: string;
  /** Why the assistant gave no answer. */
  why: string;
};

const firstOf = (blocks: Block[]) => blocks.find(({ kind, missing }) => kind === 'chart' && !missing)?.id ?? blocks.find(({ missing }) => !missing)?.id ?? '';

/** A template that is being changed. Go checks every change and keeps the draft; this shows what it answers. */
export class DraftStore extends Store<DraftState> {
  /** It was stored, so Go has forgotten it. */
  kept = false;
  private newest = 0;
  private queue: Promise<unknown> = Promise.resolve();

  constructor(draft: Draft, private readonly session: SessionStore) {
    super({ draft, chosen: firstOf(draft.blocks), page: null, failed: null, asking: false, asked: '', said: '', why: '' });
  }

  get id() {
    return this.state.draft.id;
  }

  choose = (chosen: string) => this.set({ chosen });

  show = async (dark: boolean) => {
    this.session.dark = dark;
    await this.paint();
  };
  private async paint() {
    const mine = ++this.newest;
    try {
      const page = must(await unwrap(ReportsService.View(this.session.id, this.session.query(this.id)), null));
      if (mine === this.newest) this.set({ page, failed: null });
    } catch (error) {
      if (mine === this.newest) this.set({ failed: messageOf(error) });
    }
  }
  again = () => void this.paint();

  /** Takes what Go answered. A part that is gone or new moves the choice. */
  private take(draft: Draft) {
    const before = new Set(this.state.draft.blocks.map(({ id }) => id));
    const added = draft.blocks.find(({ id }) => !before.has(id));
    const { chosen } = this.state;
    this.set({ draft, chosen: added?.id ?? (draft.blocks.some(({ id }) => id === chosen) ? chosen : firstOf(draft.blocks)) });
    void this.paint();
  }
  /** One after the other, so that two quick presses never overtake each other. */
  private next(call: () => ReturnType<typeof ReportsService.Undo>): Promise<void> {
    const work = this.queue.then(async () => this.take(must(await unwrap(call(), null))));
    this.queue = work.catch(() => {});
    return work;
  }

  change = (change: Change) => this.next(() => ReportsService.Change(this.id, new AnyChange(change)));
  undo = () => this.next(() => ReportsService.Undo(this.id));
  accept = async (keep: boolean) => {
    await this.next(() => ReportsService.Accept(this.id, keep));
    this.set({ asked: '' });
  };

  keep = async (): Promise<Card> => {
    await this.queue;
    const card = must(await unwrap(ReportsService.KeepDraft(this.id), null));
    this.kept = true;
    return card;
  };
  drop = () => void unwrap(ReportsService.DropDraft(this.id), false).catch(() => {}); // Go forgets it by itself later

  ask = async (text: string) => {
    this.set({ asking: true, asked: text, said: '', why: '' });
    try {
      await unwrap(ReportsService.Ask(this.id, this.state.chosen, text), false);
    } catch (error) {
      this.set({ asking: false, why: messageOf(error) });
    }
  };
  stopAsking = () => {
    this.set({ asking: false, asked: '' });
    void unwrap(ReportsService.StopAsk(this.id), false).catch(() => {});
  };

  /** What the assistant made waits in the draft. It is read also after a stop that came too late, since Go takes nothing else before it is answered. */
  private async hear(said: string) {
    try {
      await this.next(() => ReportsService.Current(this.id));
      if (this.state.asking) this.set({ asking: false, said });
    } catch (error) {
      if (this.state.asking) this.set({ asking: false, why: messageOf(error) });
    }
  }

  onAssistant = ({ draft, state, text, code }: ReportAssistant) => {
    if (draft !== this.id) return;
    if (state === 'failed' && this.state.asking) this.set({ asking: false, why: tellWhy(code) });
    if (state === 'done') void this.hear(text);
  };
}
