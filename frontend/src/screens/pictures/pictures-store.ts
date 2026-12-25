import { PicturesService, type PicturesView } from '../../api/localai/internal/api';
import type { Drawing, Order } from '../../api/localai/internal/fashion';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';

/** make: from words alone. edit: from photos and words. */
export type Work = 'make' | 'edit';
export type Shape = 'square' | 'tall' | 'wide';
export type PicturesState = {
  view: CallState<PicturesView>;
  /** The order on screen; empty stands for the newest. */
  shown: Record<Work, string>;
  /** Whether the edit page shows a result, not the photos to choose. */
  result: boolean;
  /** What is typed for the next pictures. It outlives the page. */
  order: Order;
  change: string;
};

export const isWaiting = ({ state }: Drawing) => state === 'queued' || state === 'running';
const FIRST: Order = { words: '', english: '', shape: 'square', count: 4, sure: false };

/** The pictures order by order, the newest first. */
export function ordersOf(state: PicturesState, work: Work): Drawing[][] {
  const orders = new Map<string, Drawing[]>();
  for (const one of (state.view.status === 'ready' && state.view.data[work].drawings) || []) orders.set(one.batch, [...(orders.get(one.batch) ?? []), one]);
  return [...orders.values()];
}

/** Something is typed that no picture was made from. */
export const hasUnused = (state: PicturesState) => !!state.change.trim() || (!!state.order.words.trim() && !ordersOf(state, 'make').some(([first]) => first?.words === state.order.words));

const orderOf = (all: Drawing[]): Order => {
  const [{ words, english, width, height }] = all as [Drawing];
  return { words, english, shape: width === height ? 'square' : width < height ? 'tall' : 'wide', count: all.length === 3 ? 4 : all.length, sure: false };
};

export class PicturesStore extends Store<PicturesState> {
  private newest = 0;
  private pictures = new Map<string, Promise<string>>();

  constructor() {
    super({ view: { status: 'loading' }, shown: { make: '', edit: '' }, result: false, order: FIRST, change: '' });
  }

  load = async () => {
    const asked = ++this.newest;
    let view: PicturesState['view'];
    try {
      const data = await unwrap(PicturesService.View(), null);
      if (!data) return;
      view = { status: 'ready', data };
    } catch (error) {
      view = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    const first = this.state.view.status !== 'ready';
    this.set({ view });
    if (view.status !== 'ready' || !first) return;
    const last = ordersOf(this.state, 'make')[0];
    if (last && !this.state.order.words) this.set({ order: orderOf(last) });
    if (view.data.edit.drawings?.some(isWaiting)) this.set({ result: true });
  };

  onChanged = () => void this.load();

  write = (order: Partial<Order>) => this.set({ order: { ...this.state.order, ...order } });
  writeChange = (change: string) => this.set({ change });
  show = (work: Work, all: Drawing[]) => {
    const batch = all[0]?.batch ?? '';
    this.set({ shown: { ...this.state.shown, [work]: batch }, ...(work === 'make' ? { order: orderOf(all) } : { result: true }) });
  };
  /** Back to the photos. */
  choose = () => this.set({ result: false });

  private read(key: string, ask: () => Parameters<typeof unwrap<string>>[0]): Promise<string> {
    let url = this.pictures.get(key);
    if (!url) {
      url = unwrap(ask(), '');
      url.catch(() => this.pictures.delete(key));
      this.pictures.set(key, url);
    }
    return url;
  }
  /** n from 1 on is a photo that the picture was made of. */
  picture = (id: string, n = 0) => this.read(`${id}/${n}`, () => PicturesService.Picture(id, n));
  photo = (id: string) => this.read(id, () => PicturesService.Photo(id));
  /** Pictures are big, so none is kept once the page is left. */
  forget = () => this.pictures.clear();

  draw = async (order: Order) => {
    await this.after(PicturesService.Draw(order), false);
    this.set({ shown: { ...this.state.shown, make: '' } });
  };
  edit = async (mine: boolean, sure: boolean) => {
    await this.after(PicturesService.Edit(this.state.change, mine, sure), false);
    this.set({ shown: { ...this.state.shown, edit: '' }, result: true });
  };
  editMore = async (id: string) => {
    await this.after(PicturesService.EditMore(id), false);
    this.set({ result: false, change: '' });
  };
  addPhotos = () => this.after(PicturesService.AddPhotos(), 0);
  removePhoto = (id: string) => this.after(PicturesService.RemovePhoto(id), false);
  remove = async (all: Drawing[]) => {
    for (const { id } of all) await unwrap(PicturesService.Remove(id), false).finally(this.load);
  };
  stop = (work: Work) => this.after(PicturesService.Stop(work), false);
  save = (ids: string[], over = '') => unwrap(PicturesService.Save(ids, over), 0);
  fetch = (work: Work, accepted: boolean) => this.after(PicturesService.Fetch(work, accepted), false);
  removePack = (work: Work) => this.after(PicturesService.RemovePack(work), false);

  private async after<T>(answer: Parameters<typeof unwrap<T>>[0], none: T): Promise<void> {
    try {
      await unwrap(answer, none);
    } finally {
      await this.load();
    }
  }
}
