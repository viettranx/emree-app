import { TranscriptService } from '../../api/localai/internal/api';
import type { Item, Transcript } from '../../api/localai/internal/workflows/transcribe';
import { CallError, messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';
import type { TranscriptMoved } from '../../lib/use-app-event';

/** left: seconds until the end, null while too little was measured to tell. */
export type Live = { done: number; left: number | null };

export type TranscriptsState = {
  list: CallState<Item[]>;
  live: Record<string, Live>;
  /** The chosen recording that was not started yet. */
  picked: Item | null;
  /** Why the last file could not be taken. */
  refused: string | null;
  /** The last file waits for FFmpeg. */
  needsFFmpeg: boolean;
  /** The recording whose text is on the page. */
  shown: Transcript | null;
};

const MEASURED_SECONDS = 10;

export class TranscriptsStore extends Store<TranscriptsState> {
  private newest = 0;
  private from = new Map<string, { at: number; done: number }>();

  constructor() {
    super({ list: { status: 'loading' }, live: {}, picked: null, refused: null, needsFFmpeg: false, shown: null });
  }

  /** The old list stays on screen until the new one is in, and only the newest answer counts. */
  load = async () => {
    const asked = ++this.newest;
    let list: TranscriptsState['list'];
    try {
      list = { status: 'ready', data: await unwrap(TranscriptService.List(), []) };
    } catch (error) {
      list = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    if (list.status === 'failed') return this.set({ list });
    const running = new Set(list.data.filter(({ state }) => state === 'running').map(({ id }) => id));
    for (const id of this.from.keys()) if (!running.has(id)) this.from.delete(id); // a pause is no measure of speed
    this.set({ list, live: Object.fromEntries(Object.entries(this.state.live).filter(([id]) => running.has(id))) });
  };

  onChanged = ({ id }: { id: string }) => {
    void this.load();
    if (this.state.shown?.id === id) void this.show(id).catch(() => this.hide()); // it may have been deleted
  };

  onProgress = ({ id, done_ms, length_ms, new: added }: TranscriptMoved) => {
    this.set({ live: { ...this.state.live, [id]: { done: done_ms, left: this.left(id, done_ms, length_ms) } } });
    if (added > 0 && this.state.shown?.id === id) void this.show(id).catch(() => {}); // the end of the work loads it again
  };

  /** Loading the model says nothing about the speed, so the clock starts at the first piece. */
  private left(id: string, done: number, length: number): number | null {
    const from = this.from.get(id);
    if (!from) {
      this.from.set(id, { at: Date.now(), done });
      return null;
    }
    const seconds = (Date.now() - from.at) / 1000;
    return seconds >= MEASURED_SECONDS && done > from.done ? ((length - done) * seconds) / (done - from.done) : null;
  }

  pick = () => this.take(TranscriptService.Pick());
  /** The same file once more, now that FFmpeg is there. */
  pickAgain = () => this.take(TranscriptService.PickAgain());

  private async take(answer: ReturnType<typeof TranscriptService.Pick>) {
    try {
      const picked = await unwrap(answer, null);
      if (picked) this.set({ picked, refused: null, needsFFmpeg: false });
    } catch (error) {
      const needsFFmpeg = error instanceof CallError && error.code === 'sound_no_decoder';
      this.set({ picked: null, refused: needsFFmpeg ? null : messageOf(error), needsFFmpeg });
    }
  }

  unpick = async () => {
    const { picked } = this.state;
    this.set({ picked: null, refused: null });
    if (picked) await unwrap(TranscriptService.Delete(picked.id), false);
  };

  start = async (language: string, words: string[]) => {
    const { picked } = this.state;
    if (!picked) return;
    await unwrap(TranscriptService.Start(picked.id, language, words), false);
    this.set({ picked: null, refused: null });
    await this.load();
  };

  show = async (id: string) => {
    this.set({ shown: await unwrap(TranscriptService.Get(id), null) });
  };
  hide = () => this.set({ shown: null });

  edit = async (id: string, seq: number, text: string) => {
    await unwrap(TranscriptService.Edit(id, seq, text), false);
    await this.show(id);
    void this.load();
  };

  pause = (id: string) => this.change(TranscriptService.Pause(id));
  resume = (id: string) => this.change(TranscriptService.Resume(id));
  remove = async (id: string) => {
    await this.change(TranscriptService.Delete(id));
    if (this.state.shown?.id === id) this.hide();
  };

  private async change(answer: ReturnType<typeof TranscriptService.Pause>) {
    try {
      await unwrap(answer, false);
    } finally {
      await this.load();
    }
  }
}
