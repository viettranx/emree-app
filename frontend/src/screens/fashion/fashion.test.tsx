import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import * as Service from '../../api/localai/internal/api/fashionservice';
import type { FashionView } from '../../api/localai/internal/api';
import type { Clip, Look, Moved } from '../../api/localai/internal/fashion';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { ModelsProvider } from '../models/models-context';
import { FashionProvider } from './fashion-context';
import { FashionScreen } from './fashion-screen';
import { FashionStore } from './fashion-store';

vi.mock('../../api/localai/internal/api/fashionservice');
const go = vi.mocked(Service);
const answer = <T,>(data: T) => Promise.resolve({ ok: true, data, error: null }) as never;
const settle = () => act(async () => { await new Promise((done) => setTimeout(done)); });
const look = (more: Partial<Look> = {}) => ({ id: 'a', name: 'Đầm xanh', place: 'cafe', state: 'ready', code: '', picture: '', newer: '', approved: false, ...more }) as Look;
const now = (more: Partial<Moved> = {}) => ({ id: '', stage: 'load', step: 0, of: 0, shown: 0, ...more }) as Moved;
const view = (looks: Look[], more: Partial<FashionView> = {}) => ({ pack: { id: 'h3', name: 'MiniMax H3', size: 78e9, accepted: true, ready: true, unpacking: false, broken: false, download: null }, card: true, ram: true, looks, places: [{ id: 'cafe', name: '', own: false }], now: now(), ...more }) as FashionView;
const open = async (data: FashionView) => {
  go.View.mockImplementation(() => answer(data));
  render(<ToastProvider><ConfirmProvider><ModelsProvider><FashionProvider><FashionScreen onBack={() => {}} /></FashionProvider></ModelsProvider></ConfirmProvider></ToastProvider>);
  await settle();
};

beforeEach(() => {
  vi.resetAllMocks();
  go.Picture.mockImplementation(() => answer('data:image/jpeg;base64,AA'));
  for (const call of [go.Approve, go.Redo, go.Make, go.Choose, go.Stop, go.Film, go.FilmAgain, go.RemoveClip, go.Fetch, go.RemovePack]) call.mockImplementation(() => answer(true));
});

it('says what a small machine lacks and offers nothing to press', async () => {
  await open(view([], { card: false }));
  expect(screen.getByText('Máy này chưa đủ cho việc này')).toBeTruthy();
  expect(screen.queryByRole('button', { name: /Tạo/ })).toBeNull();
});

it('fetches nothing before the terms are accepted', async () => {
  const ready = view([]);
  await open({ ...ready, pack: { ...ready.pack, accepted: false, ready: false } } as FashionView);
  const get = screen.getByRole<HTMLButtonElement>('button', { name: /^Tải về/ });
  expect(get.disabled).toBe(true);
  fireEvent.click(screen.getByRole('checkbox', { name: 'Tôi đã đọc và đồng ý với điều khoản' }));
  fireEvent.click(get);
  await settle();
  expect(go.Fetch).toHaveBeenCalledWith(true);
});

it('asks before it removes the engine and the models', async () => {
  await open(view([]));
  fireEvent.click(screen.getByRole('button', { name: 'Gỡ bộ mô hình' }));
  expect(go.RemovePack).not.toHaveBeenCalled();
  fireEvent.click(screen.getAllByRole('button', { name: 'Gỡ bộ mô hình' }).at(-1)!);
  await settle();
  expect(go.RemovePack).toHaveBeenCalled();
});

it('approves a picture and never offers to save one that nobody approved', async () => {
  await open(view([look({ state: 'done', picture: 'p1' })]));
  fireEvent.click(screen.getByRole('button', { name: 'Duyệt ảnh' }));
  await settle();
  expect(screen.queryByRole('button', { name: /^Lưu/ })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Duyệt ảnh này' }));
  await settle();
  expect(go.Approve).toHaveBeenCalledWith('a', true);
});

it('sends what was wrong when a picture is made again', async () => {
  await open(view([look({ state: 'done', picture: 'p1' })]));
  fireEvent.click(screen.getByRole('button', { name: 'Duyệt ảnh' }));
  await settle();
  fireEvent.click(screen.getByRole('button', { name: 'Làm lại' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Thêm hoặc thiếu chi tiết' }));
  fireEvent.change(screen.getByLabelText('Dặn thêm'), { target: { value: 'giày không có quai' } });
  fireEvent.click(screen.getByRole('button', { name: 'Tạo lại' }));
  await settle();
  expect(go.Redo).toHaveBeenCalledWith('a', { reasons: ['details'], note: 'giày không có quai' });
});

it('shows only the newest preview, and none of the picture before', async () => {
  const store = new FashionStore();
  let late: (value: unknown) => void = () => {};
  go.Picture.mockImplementationOnce(() => new Promise((done) => (late = done)) as never).mockImplementationOnce(() => answer('new'));
  store.onStep(now({ id: 'a', stage: 'draw' as Moved['stage'], step: 1, of: 6, shown: 1 }));
  store.onStep(now({ id: 'a', stage: 'draw' as Moved['stage'], step: 2, of: 6, shown: 2 }));
  await settle();
  late({ ok: true, data: 'old', error: null });
  await settle();
  expect(store.state.preview).toEqual({ id: 'a', url: 'new' });
  store.onStep(now({ id: 'b' }));
  expect(store.state.preview).toBeNull();
});

const clip = (more: Partial<Clip> = {}) => ({ id: 'c1', look: 'a', name: 'Đầm xanh', motion: 'stand', state: 'done', code: '', old: false, ...more }) as Clip;
const approved = look({ state: 'done', picture: 'p1', approved: true });

it('films only approved pictures, with the motion in the words of the person', async () => {
  await open(view([approved, look({ id: 'b', name: 'Áo khoác', state: 'done', picture: 'p2' })]));
  fireEvent.click(screen.getByRole('button', { name: /Quay clip/ }));
  expect(screen.queryByRole('checkbox', { name: 'Áo khoác' })).toBeNull();
  fireEvent.click(screen.getByRole('radio', { name: 'Tự viết' }));
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Quay 1 clip' }).disabled).toBe(true);
  fireEvent.change(screen.getByLabelText('Động tác bạn muốn'), { target: { value: 'vuốt nhẹ tóc' } });
  fireEvent.click(screen.getByRole('button', { name: 'Quay 1 clip' }));
  await settle();
  expect(go.Film).toHaveBeenCalledWith(['a'], 'own', 'vuốt nhẹ tóc');
});

it('counts only clips of approved pictures when saving', async () => {
  go.Save.mockImplementation(() => answer(2));
  await open(view([approved], { clips: [clip(), clip({ id: 'c2', old: true })] }));
  fireEvent.click(screen.getByRole('button', { name: /Quay clip/ }));
  expect(screen.getByRole('checkbox', { name: '1 clip' })).toBeTruthy();
  expect(screen.queryByRole('checkbox', { name: /Ghép/ })).toBeNull();
  expect(screen.getAllByRole('button', { name: 'Quay lại clip này' })).toHaveLength(1);
  fireEvent.click(screen.getByRole('button', { name: 'Lưu' }));
  await settle();
  expect(go.Save).toHaveBeenCalledWith({ pictures: true, clips: true, joined: false });
});

it('opens on the clips in work', async () => {
  await open(view([approved], { clips: [clip({ id: 'c0' }), clip({ state: 'running' })], now: now({ id: 'c1', stage: 'draw' as Moved['stage'], step: 3, of: 8 }) }));
  expect(screen.getByText('Đang quay clip 1 trên 1')).toBeTruthy();
  go.View.mockImplementation(() => answer(view([approved], { clips: [clip({ id: 'c0' })] })));
  fireEvent.click(screen.getByRole('button', { name: 'Dừng' }));
  await settle();
  expect(go.Stop).toHaveBeenCalled();
  expect(screen.queryByText(/Đã xong/)).toBeNull();
  expect(screen.getByRole('button', { name: 'Lưu' })).toBeTruthy();
});
