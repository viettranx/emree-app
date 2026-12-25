import { FashionService, type FashionPack, type FashionView } from '../../api/localai/internal/api';
import type { Clip, Look, Moved, Parts, Wish } from '../../api/localai/internal/fashion';
import { messageOf, unwrap } from '../../lib/call';
import { Store } from '../../lib/store';
import type { CallState } from '../../lib/use-call';

/** pick: outfits and places. making: the pictures come to life. review: one picture beside the outfit. film: which pictures become clips. filming: the clips come to life. watch: play and save. */
export type FashionPage = 'pick' | 'making' | 'review' | 'film' | 'filming' | 'watch';
export type FashionState = {
  view: CallState<FashionView>;
  page: FashionPage;
  /** The person looks at what was made before, without the engine. */
  browsing: boolean;
  /** The outfit under review. */
  shown: string;
  /** The picture in work; its id is empty while there is none. */
  now: Moved;
  /** The newest preview of the picture in work, still blurred. */
  preview: { id: string; url: string } | null;
};
export type Kind = 'face' | 'place' | 'outfit' | 'picture' | 'newer';

/** The pack stays on the disk as it was fetched, and once more unpacked in part. */
export const onDisk = ({ size }: FashionPack) => size + 6.5e9;
export const isWaiting = ({ state }: { state: string }) => state === 'queued' || state === 'running';
/** What a picture is made for: a first one, not one made again. */
export const isNew = (look: Look) => !look.picture;
export const looksOf = ({ view }: FashionState): Look[] => (view.status === 'ready' ? (view.data.looks ?? []) : NONE);
export const clipsOf = ({ view }: FashionState): Clip[] => (view.status === 'ready' ? (view.data.clips ?? []) : NONE);
const NONE: never[] = [];
const IDLE: Moved = { id: '', stage: '' as Moved['stage'], step: 0, of: 0, shown: 0 };

export class FashionStore extends Store<FashionState> {
  private newest = 0;
  private asked = 0;
  private pictures = new Map<string, Promise<string>>();

  constructor() {
    super({ view: { status: 'loading' }, page: 'pick', browsing: false, shown: '', now: IDLE, preview: null });
  }

  /** The old view stays on screen until the new one is in, and only the newest answer counts. */
  load = async () => {
    const asked = ++this.newest;
    let view: FashionState['view'];
    try {
      const data = await unwrap(FashionService.View(), null);
      if (!data) return;
      view = { status: 'ready', data };
    } catch (error) {
      view = { status: 'failed', message: messageOf(error) };
    }
    if (asked !== this.newest) return;
    if (view.status === 'failed') return this.set({ view });
    const looks = view.data.looks ?? [];
    const now = view.data.now;
    const making = looks.some((look) => isWaiting(look) && isNew(look)) ? 'making' : (view.data.clips ?? []).some(isWaiting) ? 'filming' : 'pick';
    const page = this.state.page === 'pick' ? making : this.state.page;
    this.set({ view, page, now, preview: this.state.preview?.id === now.id ? this.state.preview : null });
    if (now.shown > 0 && !this.state.preview) void this.fetchPreview(now.id);
  };

  onChanged = () => void this.load();

  onStep = (now: Moved) => {
    const fresh = now.id !== this.state.now.id;
    const more = now.shown > (fresh ? 0 : this.state.now.shown);
    this.set({ now, preview: fresh ? null : this.state.preview });
    if (more) void this.fetchPreview(now.id);
  };

  private async fetchPreview(id: string) {
    const asked = ++this.asked;
    const url = await unwrap(FashionService.Picture('preview', id), '').catch(() => ''); // the picture may be finished by now
    if (url && asked === this.asked && this.state.now.id === id) this.set({ preview: { id, url } });
  }

  /** version changes when the picture behind the same name does. */
  picture(kind: Kind, id: string, version: string): Promise<string> {
    const key = `${kind}/${id}/${version}`;
    let url = this.pictures.get(key);
    if (!url) {
      url = unwrap(FashionService.Picture(kind, id), '');
      url.catch(() => this.pictures.delete(key));
      this.pictures.set(key, url);
    }
    return url;
  }
  clip = (id: string) => unwrap(FashionService.Clip(id), '');
  /** Pictures are big, so none is kept once the page is left. */
  forget = () => this.pictures.clear();

  go = (page: FashionPage) => this.set({ page });
  show = (id: string) => this.set({ page: 'review', shown: id });

  addOutfits = () => this.change(FashionService.AddOutfits(), 0);
  addPlaces = () => this.change(FashionService.AddPlaces(), 0);
  setPlace = (id: string, place: string) => this.change(FashionService.SetPlace(id, place), false);
  removeOutfit = (id: string) => this.change(FashionService.RemoveOutfit(id), false);
  removePlace = (id: string) => this.change(FashionService.RemovePlace(id), false);
  approve = (id: string, on: boolean) => this.change(FashionService.Approve(id, on), false);
  choose = (id: string, newer: boolean) => this.change(FashionService.Choose(id, newer), false);
  redo = (id: string, wish: Wish) => this.change(FashionService.Redo(id, wish), false);
  stop = () => this.change(FashionService.Stop(), false);
  save = (parts: Parts) => unwrap(FashionService.Save(parts), 0);
  removeClip = (id: string) => this.change(FashionService.RemoveClip(id), false);
  film = async (looks: string[], motion: string, words: string) => {
    await this.change(FashionService.Film(looks, motion, words), false);
    this.go('filming');
  };
  filmAgain = async (id: string) => {
    await this.change(FashionService.FilmAgain(id), false);
    this.go('filming');
  };
  fetch = () => this.change(FashionService.Fetch(true), false);
  removePack = async () => {
    await this.change(FashionService.RemovePack(), false);
    this.browse(false);
  };
  browse = (browsing: boolean) => this.set({ browsing });
  make = async () => {
    await this.change(FashionService.Make(), false);
    this.go('making');
  };

  private async change<T>(answer: Parameters<typeof unwrap<T>>[0], none: T): Promise<void> {
    try {
      await unwrap(answer, none);
    } finally {
      await this.load();
    }
  }
}
