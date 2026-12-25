// Pictures for the fake Go side. The files are results of the real models.
import { photo } from './fake-photos.mjs';

const read = (file) => file.endsWith('.jpg') ? photo(file, 'image/jpeg') : photo(`${file}.webp`, 'image/webp');

const MB = 1e6;
export const pack = (more = {}) => ({ id: 'z-image-turbo', name: 'Z-Image Turbo', size: 15_461 * MB, terms: false, accepted: true, ready: true, shared: false, unpacking: false, broken: false, download: null, ...more });
export const editPack = (more = {}) => pack({ id: 'minimax-h3-image', name: 'MiniMax H3', size: 52_582 * MB, terms: true, shared: true, ...more });
export const moving = (id, total, done) => ({ model: id, state: 'running', code: '', bytes_done: done, bytes_total: total, speed: 38 * MB, eta: Math.round((total - done) / (38 * MB)) });

const COFFEE = 'Ly cà phê sữa đá trên bàn gỗ, nắng sớm, phía sau có cây xanh, phong cách ấm áp';
const ENGLISH = 'A clear glass of Vietnamese iced coffee with condensed milk on a light wooden table, early morning sunlight, green plants softly blurred behind, warm and cozy mood. Realistic photo, natural colours, no text, no logo.';
export const drawing = (id, more = {}) => ({ id, batch: 'coffee', kind: 'make', words: COFFEE, english: ENGLISH, width: 1024, height: 1024, inputs: 0, state: 'done', code: '', ...more });
export const coffees = (...states) => [1, 2, 3, 4].map((n) => drawing(`ai-coffee-${n}`, { state: states[n - 1] ?? 'done' }));
export const OLD = [drawing('ai-pho', { batch: 'pho', words: 'Tô phở bò nóng, hành lá, chanh ớt để bên cạnh, nhìn từ trên xuống', width: 1280, height: 720 })];
const edited = (id, words, inputs, more = {}) => drawing(id, { batch: id, kind: 'edit', words, inputs, ...more });
export const GREEN = edited('ai-bag-green', 'Đổi túi sang màu xanh rêu, giữ nguyên nền', 1);
export const JOINED = edited('ai-bag-coffee', 'Đặt túi ở ảnh 1 lên bàn, cạnh ly cà phê ở ảnh 2', 2);
export const BAG = { id: 'ai-bag', name: 'tui-vai.jpg', made: false };
export const CUP = { id: 'ai-coffee-1', name: 'Ly cà phê sữa đá chụp ở quán sáng chủ nhật.jpg', made: false };

export const NOW = { id: '', stage: '', step: 0, of: 0, shown: 0 };
export const fakePictures = ({ make = {}, edit = {}, ...more } = {}) => ({ photos: [], now: NOW, preview: 'ai-coffee-3', ...more, make: { pack: pack(), fits: true, drawings: [], ...make }, edit: { pack: editPack(), fits: true, drawings: [], ...edit } });

export const pictureCalls = (state) => ({
  'PicturesService.View': () => state.pictures,
  'PicturesService.Picture': (id, n) => read(n ? [BAG, CUP][n - 1].id : id),
  'PicturesService.Photo': (id) => read(id),
  'PicturesService.AddPhotos': () => state.pictures.photos.push(CUP),
  'PicturesService.RemovePhoto': (id) => ((state.pictures.photos = state.pictures.photos.filter((one) => one.id !== id)), true),
  'PicturesService.Draw': () => true,
  'PicturesService.Edit': () => true,
  'PicturesService.EditMore': () => true,
  'PicturesService.Remove': () => true,
  'PicturesService.Stop': () => true,
  'PicturesService.Save': (ids) => ids.length,
  'PicturesService.Fetch': () => true,
  'PicturesService.RemovePack': () => true,
  'FashionService.View': () => ({ pack: state.pictures.edit.pack, card: true, ram: true, looks: [], places: [], clips: [], now: state.pictures.now }),
  'FashionService.Picture': () => read(state.pictures.preview),
  'FashionService.Terms': () => 'MINIMAX H3 COMMUNITY LICENSE\n\nA sample for the check of the page. The app shows the full text here.',
});
