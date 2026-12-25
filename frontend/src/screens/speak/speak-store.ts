import { SpeakService, type SpeakView } from '../../api/localai/internal/api';
import type { Line, Reading } from '../../api/localai/internal/speak';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';

export type Order = { text: string; title: string; voice: string; speed: number; gap: number };
export type SpeakState = {
  view: CallState<SpeakView>;
  /** Whether a new text is being prepared, not the reading shown. */
  writing: boolean;
  /** What is typed for the next reading. It outlives the page. */
  order: Order;
};

const VOICE = 'Hải Đăng';
export const isThere = ({ state }: Line) => state === 'read' || state === 'heard';
export const readingOf = (state: SpeakState): Reading | null => (state.view.status === 'ready' ? state.view.data.reading : null);

export class SpeakStore extends Store<SpeakState> {
  private newest = 0;

  constructor() {
    super({ view: { status: 'loading' }, writing: false, order: { text: '', title: '', voice: VOICE, speed: 1, gap: 700 } });
  }

  load = async () => {
    const asked = ++this.newest;
    let view: SpeakState['view'];
    try {
      const data = await unwrap(SpeakService.View(), null);
      if (!data) return;
      view = { status: 'ready', data };
    } catch (error) {
      view = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    const first = this.state.view.status !== 'ready';
    const before = view.status === 'ready' ? view.data.reading : null;
    this.set({ view, ...(first && before && { order: { ...this.state.order, voice: before.voice, speed: before.speed, gap: before.gap } }) });
  };
  onChanged = () => void this.load();

  write = (order: Partial<Order>) => this.set({ order: { ...this.state.order, ...order } });
  /** To the form for a new text, or back to the reading. */
  compose = (writing: boolean) => this.set({ writing });

  /** Answers whether the document had more than can be read. */
  pick = async (): Promise<boolean> => {
    const file = await unwrap(SpeakService.PickText(), null);
    if (file) this.write({ text: file.text, title: file.name });
    return file?.cut ?? false;
  };
  start = async () => {
    await this.after(SpeakService.Start(this.state.order));
    this.set({ writing: false, order: { ...this.state.order, text: '', title: '' } });
  };
  stop = () => this.after(SpeakService.Stop());
  goOn = () => this.after(SpeakService.Go());
  voice = (voice: string) => this.after(SpeakService.Voice(voice));
  redo = (seq: number, say: string) => this.after(SpeakService.Redo(seq, say));
  pace = (speed: number, gap: number) => this.after(SpeakService.Pace(speed, gap));
  fetch = () => this.after(SpeakService.Fetch());
  removePack = () => this.after(SpeakService.RemovePack());
  /** The name of the new file, or nothing when the person changed their mind. */
  save = (kind: string) => unwrap(SpeakService.Save(kind), '');

  private async after(answer: ReturnType<typeof SpeakService.Stop>): Promise<void> {
    try {
      await unwrap(answer, false);
    } finally {
      await this.load();
    }
  }
}
