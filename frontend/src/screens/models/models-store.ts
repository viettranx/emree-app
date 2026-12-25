import { ModelsService } from '../../api/localai/internal/api';
import { State, type Progress } from '../../api/localai/internal/downloads';
import { View, type Model } from '../../api/localai/internal/models';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';

export type ImportResult = { ok: true; names: string[]; unknown: number } | { ok: false; message: string };

export type ModelsState = {
  view: CallState<View>;
  /** What the events said since the view was asked for. It counts more than the download in the view. */
  progress: Record<string, Progress>;
  importing: boolean;
  imported: ImportResult | null;
};

/** Lives above the pages: downloads and imports go on while the person looks elsewhere. */
export class ModelsStore extends Store<ModelsState> {
  private clock = 0;
  private newest = 0;
  private heard = new Map<string, number>(); // when the last event of a model came
  private finished = new Set<string>(); // models whose last event was the end of a download or import

  constructor() {
    super({ view: { status: 'loading' }, progress: {}, importing: false, imported: null });
  }

  /** The old view stays on screen until the new one is in, and only the newest answer counts. */
  load = async () => {
    const asked = (this.newest = ++this.clock);
    let view: ModelsState['view'];
    try {
      view = { status: 'ready', data: await unwrap(ModelsService.GetModels(), new View()) };
    } catch (error) {
      view = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    // An event that came after the question is newer than the answer. The view never knows of an import.
    const newer = ([id, { state }]: [string, Progress]) => (this.heard.get(id) ?? 0) > asked || (this.state.importing && state === State.Importing && !this.finished.has(id));
    this.set({ view, progress: Object.fromEntries(Object.entries(this.state.progress).filter(newer)) });
  };

  onProgress = (progress: Progress) => {
    const { id, state } = progress;
    const done = state === State.Done;
    // Before the page was opened for the first time there is nothing to bring up to date.
    const opened = this.state.view.status !== 'loading';
    this.heard.set(id, ++this.clock);
    if (done) this.finished.add(id);
    else this.finished.delete(id);
    // The last step stays on screen until the view knows the model is here, so nothing in between is ever drawn.
    if (!done || !opened) this.set({ progress: { ...this.state.progress, [id]: progress } });
    if (opened && (done || state === State.Cancelled)) void this.load();
  };

  download = (id: string) => this.call(ModelsService.Download(id));
  pause = (id: string) => this.call(ModelsService.Pause(id));
  resume = (id: string) => this.call(ModelsService.Resume(id));
  cancel = (id: string) => this.call(ModelsService.Cancel(id));

  useFor = async (role: string, id: string) => {
    await this.call(ModelsService.UseFor(role, id));
    await this.load();
  };

  remove = async (id: string) => {
    await this.call(ModelsService.Remove(id));
    await this.load();
  };

  private async call(answer: ReturnType<typeof ModelsService.Download>) {
    await unwrap(answer, false);
  }

  importFolder = async () => {
    this.set({ importing: true, imported: null });
    let imported: ImportResult | null;
    try {
      const got = await unwrap(ModelsService.PickAndImport(), null);
      imported = got && { ok: true, names: this.namesOf(got.models), unknown: got.unknown };
    } catch (error) {
      imported = { ok: false, message: messageOf(error) };
    }
    this.set({ importing: false, imported });
    await this.load();
  };

  hideImported = () => this.set({ imported: null });

  private namesOf(ids: string[]): string[] {
    const { view } = this.state;
    const names = view.status === 'ready' ? view.data.models.filter(({ id }) => ids.includes(id)).map(({ name }) => name) : [];
    return [...new Set(names)];
  }
}

/** The download of a model as it is now, or null. */
export function progressOf(state: ModelsState, model: Model): Progress | null {
  const now = state.progress[model.id] ?? model.download;
  return now?.state === State.Cancelled ? null : now;
}
