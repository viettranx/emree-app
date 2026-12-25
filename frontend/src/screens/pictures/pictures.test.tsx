import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import type { PicturesView } from '../../api/localai/internal/api';
import * as Fashion from '../../api/localai/internal/api/fashionservice';
import * as Service from '../../api/localai/internal/api/picturesservice';
import type { Drawing, Photo } from '../../api/localai/internal/fashion';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { FashionProvider } from '../fashion/fashion-context';
import { ModelsProvider } from '../models/models-context';
import { PicturesProvider } from './pictures-context';
import { PicturesScreen } from './pictures-screen';
import { moved } from './words-box';
import type { Work } from './pictures-store';

vi.mock('../../api/localai/internal/api/picturesservice');
vi.mock('../../api/localai/internal/api/fashionservice');
const go = vi.mocked(Service);
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const refuse = (code: string, message_vi: string) => Promise.resolve({ ok: false, data: null, error: { code, message_vi } }) as never;
const settle = () => act(async () => { await new Promise((done) => setTimeout(done)); });

const pack = { id: 'p', name: 'Mô hình', size: 5e9, terms: false, accepted: true, ready: true, shared: false, unpacking: false, broken: false, download: null };
const cup = { id: 'a', batch: 'b', kind: 'make', words: 'Ly cà phê', english: 'A cup of coffee', width: 1024, height: 1024, inputs: 0, state: 'done', code: '' } as Drawing;
const open = async (work: Work, change: { make?: object; edit?: object; photos?: Photo[] } = {}) => {
  const view = { photos: change.photos ?? [], now: { id: '', stage: '', step: 0, of: 0, shown: 0 }, make: { pack, fits: true, drawings: [], ...change.make }, edit: { pack, fits: true, drawings: [], ...change.edit } } as unknown as PicturesView;
  go.View.mockImplementation(() => answer(view));
  render(<ToastProvider><ConfirmProvider><ModelsProvider><FashionProvider><PicturesProvider><PicturesScreen work={work} onWork={() => {}} onBack={() => {}} /></PicturesProvider></FashionProvider></ModelsProvider></ConfirmProvider></ToastProvider>);
  await settle();
};
const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>('button', { name });
const write = (name: string, value: string) => fireEvent.change(screen.getByRole('textbox', { name }), { target: { value } });

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(Fashion).View.mockImplementation(() => answer(null));
  for (const read of [go.Picture, go.Photo]) read.mockImplementation(() => answer('data:image/jpeg;base64,AA'));
  for (const call of [go.Draw, go.Edit, go.Fetch]) call.mockImplementation(() => answer(true));
});

it('keeps the English of the same words and drops it for others', async () => {
  await open('make', { make: { drawings: [cup] } });
  fireEvent.click(button('Vẽ lại'));
  await settle();
  expect(go.Draw).toHaveBeenLastCalledWith({ words: 'Ly cà phê', english: 'A cup of coffee', shape: 'square', count: 1, sure: false });
  write('Bạn muốn vẽ gì?', 'Tô phở');
  fireEvent.click(button('Vẽ ảnh'));
  await settle();
  expect(go.Draw).toHaveBeenLastCalledWith({ words: 'Tô phở', english: '', shape: 'square', count: 1, sure: false });
});

it('says at the words why a picture is refused', async () => {
  await open('make');
  go.Draw.mockImplementation(() => refuse('picture_refused', 'Không vẽ ảnh nhạy cảm.'));
  write('Bạn muốn vẽ gì?', 'Ảnh không được phép');
  fireEvent.click(button('Vẽ ảnh'));
  await settle();
  expect(screen.getByRole('textbox', { name: 'Bạn muốn vẽ gì?' }).getAttribute('aria-invalid')).toBe('true');
  expect(screen.getByRole('alert').textContent).toBe('Không vẽ ảnh nhạy cảm.');
});

it('edits a photo only after the person says that it may be used', async () => {
  await open('edit', { photos: [{ id: 'x', name: 'tui.jpg', made: false }] });
  write('Bạn muốn sửa gì?', 'Đổi màu túi');
  fireEvent.click(button('Sửa ảnh'));
  const yes = screen.getAllByRole<HTMLButtonElement>('button', { name: 'Sửa ảnh' }).at(-1)!;
  expect(yes.disabled).toBe(true);
  expect(go.Edit).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Tôi có quyền sử dụng ảnh này' }));
  fireEvent.click(yes);
  await settle();
  expect(go.Edit).toHaveBeenCalledWith('Đổi màu túi', true, false);
});

it('fetches a model with terms only after a yes', async () => {
  await open('edit', { edit: { pack: { ...pack, terms: true, accepted: false, ready: false, better_ram: 64 } } });
  expect(screen.getByText('Máy nên có RAM 64 GB')).toBeTruthy();
  fireEvent.click(button('Tải về'));
  expect(go.Fetch).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Tôi đã đọc và đồng ý với điều khoản' }));
  fireEvent.click(button(/^Tải về 5/));
  await settle();
  expect(go.Fetch).toHaveBeenCalledWith('edit', true);
});

it('offers nothing to press on a small machine', async () => {
  await open('make', { make: { fits: false } });
  write('Bạn muốn vẽ gì?', 'Ly cà phê');
  expect(screen.getByText('Máy này chưa vẽ được ảnh')).toBeTruthy();
  expect(button('Vẽ ảnh').disabled).toBe(true);
});

it('warns about somebody who exists and lets the person go on', async () => {
  await open('make');
  go.Draw.mockImplementation((order) => (order.sure ? answer(true) : refuse('picture_real_person', 'Người có thật.')));
  write('Bạn muốn vẽ gì?', 'Một ca sĩ có tên');
  fireEvent.click(button('Vẽ ảnh'));
  await settle();
  expect(screen.getByRole('dialog').textContent).toContain('người có thật');
  fireEvent.click(button('Vẫn làm'));
  await settle();
  expect(go.Draw).toHaveBeenLastCalledWith(expect.objectContaining({ words: 'Một ca sĩ có tên', sure: true }));
  expect(screen.queryByRole('alert')).toBeNull();
});

it('moves, resizes and turns the words with the pointer', () => {
  const words = { text: 'a', x: 0.5, y: 0.5, size: 0.1, wide: 0.8, turn: 0, plate: 'none' as const };
  const go = (grip: 'move' | 'size' | 'width' | 'turn', from: [number, number], to: [number, number], turn = 0) =>
    moved(grip, { ...words, turn }, { wide: 0.4, high: 0.2 }, { x: from[0], y: from[1] }, { x: to[0], y: to[1] }, { width: 400, height: 400 });
  expect(go('move', [200, 200], [100, 240])).toEqual({ x: 0.25, y: 0.6 });
  expect(go('move', [200, 200], [203, 900])).toEqual({ x: 0.5, y: 1 }); // the middle draws it in, and it stays on the picture
  expect(go('size', [280, 240], [360, 280]).size).toBeCloseTo(0.2);
  expect(go('width', [280, 200], [300, 200]).wide).toBeCloseTo(0.5);
  expect(go('width', [200, 280], [200, 300], 90).wide).toBeCloseTo(0.5);
  expect(go('turn', [200, 150], [300, 203])).toEqual({ turn: 90 });
  expect(go('turn', [200, 150], [270, 130])).toEqual({ turn: 45 });
});
