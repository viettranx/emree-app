import { TranslateService, type Languages, type PickedFile } from '../../api/localai/internal/api';
import type { Item } from '../../api/localai/internal/workflows/translate';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { DocumentProgress } from '../../lib/translate-events';
import type { CallState } from '../../lib/use-call';

/** left: seconds until the end, null while too little was measured to tell. */
export type Live = DocumentProgress & { left: number | null };

export type DocumentState = {
  list: CallState<Item[]>;
  /** What the events said about the document in work. */
  live: Record<string, Live>;
  /** Asked to stop, but the paragraph in work is finished first. */
  leaving: Record<string, true>;
  picked: PickedFile | null;
  /** Why the last file could not be taken. */
  refused: string | null;
  /** The finished document whose result is open. */
  open: string | null;
};

const MEASURED_SECONDS = 20;
const MEASURED_FRACTION = 0.02;

export class DocumentStore extends Store<DocumentState> {
  private newest = 0;
  private from = new Map<string, { at: number; fraction: number }>();

  constructor() {
    super({ list: { status: 'loading' }, live: {}, leaving: {}, picked: null, refused: null, open: null });
  }

  /** The old list stays on screen until the new one is in, and only the newest answer counts. */
  load = async () => {
    const asked = ++this.newest;
    let list: DocumentState['list'];
    try {
      list = { status: 'ready', data: await unwrap(TranslateService.ListDocuments(), []) };
    } catch (error) {
      list = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    if (list.status === 'failed') return this.set({ list });
    const running = new Set(list.data.filter(({ state }) => state === 'running').map(({ id }) => id));
    const keep = <T,>(record: Record<string, T>) => Object.fromEntries(Object.entries(record).filter(([id]) => running.has(id)));
    for (const id of this.from.keys()) if (!running.has(id)) this.from.delete(id); // a pause is no measure of speed
    const before = this.state.list;
    const finished = before.status === 'ready' && list.data.find(({ id, state }) => state === 'done' && before.data.some((old) => old.id === id && old.state !== 'done'));
    this.set({ list, live: keep(this.state.live), leaving: keep(this.state.leaving), open: finished ? finished.id : this.state.open });
  };

  onChanged = () => void this.load();

  onProgress = (progress: DocumentProgress) => {
    this.set({ live: { ...this.state.live, [progress.run]: { ...progress, left: this.left(progress) } } });
  };

  /** Paragraphs known from before pass in no time, so the clock starts at the first one that is new. */
  private left({ run, fraction }: DocumentProgress): number | null {
    const { list } = this.state;
    const known = list.status === 'ready' ? (list.data.find(({ id }) => id === run)?.progress ?? 0) : 0;
    const from = this.from.get(run);
    if (!from) {
      if (fraction > known) this.from.set(run, { at: Date.now(), fraction });
      return null;
    }
    const seconds = (Date.now() - from.at) / 1000;
    const moved = fraction - from.fraction;
    return seconds >= MEASURED_SECONDS && moved >= MEASURED_FRACTION ? ((1 - fraction) * seconds) / moved : null;
  }

  pick = async () => {
    try {
      const picked = await unwrap(TranslateService.PickDocument(), null);
      if (picked) this.set({ picked, refused: null });
    } catch (error) {
      this.set({ picked: null, refused: messageOf(error) });
    }
  };

  unpick = () => this.set({ picked: null, refused: null });

  start = async (languages: Languages) => {
    const { picked } = this.state;
    if (!picked) return;
    try {
      await unwrap(TranslateService.StartDocument(picked.token, languages), '');
      this.set({ picked: null, refused: null });
    } catch (error) {
      this.set({ refused: messageOf(error) });
    }
    await this.load();
  };

  resume = (run: string) => this.change(TranslateService.Resume(run));
  remove = (run: string) => this.change(TranslateService.Delete(run));
  pause = (run: string) => this.leave(run, TranslateService.Pause(run));
  cancel = (run: string) => this.leave(run, TranslateService.Cancel(run));
  toggle = (run: string) => this.set({ open: this.state.open === run ? null : run });

  private async leave(run: string, answer: ReturnType<typeof TranslateService.Pause>) {
    await this.change(answer);
    const { list } = this.state;
    if (list.status === 'ready' && list.data.some(({ id, state }) => id === run && state === 'running')) this.set({ leaving: { ...this.state.leaving, [run]: true } });
  }

  /** Go tells of a change only for the document in work, so the list is loaded after every call. */
  private async change(answer: ReturnType<typeof TranslateService.Pause>) {
    try {
      await unwrap(answer, false);
    } finally {
      await this.load();
    }
  }
}
