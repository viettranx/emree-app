import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { ModelsService } from '../../api/localai/internal/api';
import { Progress, State } from '../../api/localai/internal/downloads';
import { Lowest, Result, Status } from '../../api/localai/internal/fit';
import { Machine, Model, View } from '../../api/localai/internal/models';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { formatCardMemory } from '../../lib/format';
import { tellFit, tellReason } from './fit-text';
import { ModelsProvider } from './models-context';
import { ModelsScreen } from './models-screen';
import { MachineCard } from './machine-card';
import { nameOf, tellUnused } from './unused-card';

vi.mock('../../api/localai/internal/api/modelsservice');

const GiB = 1024 ** 3;
const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const model = (name: string, more: Partial<Model> = {}) =>
  new Model({
    id: name, family: name, name, quant: 'Q4_K_M', tier: 2, label: 'Cân bằng', size: 6e9, roles: ['chat'], offered: true,
    best_for: [], used_for: [], chosen_for: [], fit: new Result({ status: Status.Ready, reasons: [] }), ...more,
  });
const view = (...models: Model[]) => vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View({ machine: new Machine({ cpu: 'Chip' }), engine_ready: true, models })));
const tell = (id: string, state: State, more: Partial<Progress> = {}) => act(() => send(new Progress({ id, state, bytes_done: 3e9, bytes_total: 6e9, ...more })));
const card = (name: string) => within(screen.getByRole('article', { name }));

let send: (progress: Progress) => void;

const show = async () => {
  render(<ToastProvider><ConfirmProvider><ModelsProvider><ModelsScreen /></ModelsProvider></ConfirmProvider></ToastProvider>);
  await screen.findAllByRole('article');
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: (event: { data: Progress }) => void) => {
    if (name === 'download.progress') send = (data) => handle({ data });
    return () => {};
  }) as never);
});

test('the small model for speaking says what it is good at, and when it listens', async () => {
  view(model('Nhỏ', { roles: ['speech'], voice: true, hears: true }), model('Lớn', { roles: ['speech'] }));
  await show();
  expect(card('Nhỏ').getByText('Đang nghe bạn nói trong khung chat')).toBeTruthy();
  expect(card('Nhỏ').getByText(/hợp nhất khi bạn nói/)).toBeTruthy();
  expect(card('Lớn').queryByText(/khung chat/)).toBeNull();
});

test('progress changes only the card of its own model, and the end loads the list again', async () => {
  view(model('Một', { best_for: ['chat'] }), model('Hai'));
  await show();
  const other = screen.getByRole('article', { name: 'Hai' }).innerHTML;
  tell('Một', State.Running, { speed: 10e6 });
  expect(card('Một').getByText('50%')).toBeTruthy();
  expect(card('Một').getByText('còn 5 phút')).toBeTruthy();
  expect(screen.getByRole('article', { name: 'Hai' }).innerHTML).toBe(other);
  tell('Một', State.Running, { speed: 0 });
  expect(card('Một').queryByText(/còn/)).toBeNull();

  view(model('Một', { installed: true, used_for: ['chat'] }), model('Hai'));
  tell('Một', State.Done);
  await waitFor(() => expect(card('Một').getByText('Đang dùng để trò chuyện')).toBeTruthy());
  expect(card('Một').queryByRole('progressbar')).toBeNull();
});

test('a model that cannot run or is not offered has no download button', async () => {
  const fit = new Result({ status: Status.Locked, reasons: [{ code: 'memory_too_small', values: { need: 20 * GiB, usable: 10 * GiB } }], lowest: new Lowest({ mac: 32, gpu: 24 }) });
  view(model('Vừa'), model('Khoá', { fit }), model('Chưa mở', { offered: false }));
  await show();
  expect(card('Vừa').getByRole('button', { name: 'Tải về' })).toBeTruthy();
  expect(card('Khoá').queryByRole('button', { name: /^Tải/ })).toBeNull();
  expect(card('Khoá').getByText('Cần Mac 32 GB hoặc card đồ hoạ 24 GB')).toBeTruthy();
  expect(card('Chưa mở').queryByRole('button', { name: /^Tải/ })).toBeNull();
  expect(card('Chưa mở').getAllByRole('img', { name: 'Đang kiểm tra, chưa tải được' }).length).toBeGreaterThan(0);
});

test('another model can be used, and the choice given back to the app', async () => {
  vi.mocked(ModelsService.UseFor).mockImplementation(() => answer(true));
  view(model('Một', { installed: true, used_for: ['chat'], chosen_for: ['chat'] }), model('Hai', { installed: true }));
  await show();
  fireEvent.click(card('Hai').getByRole('button', { name: 'Dùng cho trò chuyện' }));
  await waitFor(() => expect(ModelsService.UseFor).toHaveBeenCalledWith('chat', 'Hai'));
  fireEvent.click(card('Một').getByRole('button', { name: 'Để app tự chọn' }));
  await waitFor(() => expect(ModelsService.UseFor).toHaveBeenCalledWith('chat', ''));
});

test('reasons and their values become sentences', () => {
  const say = (code: string, values?: Record<string, number>) => tellReason({ code, values }).replaceAll('\u00a0', ' ');
  expect(say('memory_too_small', { need: 17.5 * GiB, usable: 10.7 * GiB })).toBe('Cần khoảng 17,5 GB bộ nhớ, máy này dành được nhiều nhất 10,7 GB.');
  expect(say('memory_in_use', { need: 8 * GiB, usable: 6 * GiB, missing: 2 * GiB })).toContain('còn thiếu khoảng 2 GB');
  expect(say('tight', { left: 0.3 * GiB })).toContain('khoảng 0,3 GB');
  expect(say('reading_slow', { seconds: 150, limit: 120 })).toContain('khoảng 3 phút');
  expect(say('output_slow', { tokens_per_s: 3.6, comfort: 8 })).toBe('Viết khoảng 4 chữ/s.');
  for (const code of ['memory_unknown', 'context_over_model_limit', 'trial_failed', 'runs_on_cpu', 'vision_on_cpu']) expect(say(code)).not.toBe(say('something_new'));
  const slow = new Result({ status: Status.Slow, reasons: [{ code: 'runs_on_cpu' }], lowest: new Lowest({ mac: 16, gpu: 8 }) });
  expect(tellFit(slow)).toMatch(/^Chạy được nhưng chậm\. .*Muốn nhanh hơn thì cần Mac 16 GB hoặc card đồ hoạ 8 GB\.$/);
  expect(tellFit(new Result({ status: Status.Locked, reasons: [], lowest: new Lowest() }))).toContain('Cần máy mạnh hơn hẳn');
});

test('a card the app cannot use is told, and only called slow when no other card works', () => {
  const text = (more: Partial<Machine>) => tellUnused(new Machine(more));
  expect(text({ gpu: 'AMD' })).toBeNull();
  expect(text({ unused: 'RTX 4060' })).toMatchObject({ title: 'App chưa dùng được RTX 4060', text: expect.stringContaining('sẽ chậm') });
  const other = text({ unused: 'GTX 1060', gpu: 'RX 7600' })?.text;
  expect(other).toContain('đang dùng RX 7600');
  expect(other).not.toContain('chậm');
});

test('the machine is called after its graphics card, also when the app cannot use it yet', () => {
  const broken = new Machine({ cpu: 'AMD Ryzen 9', vendor: 'nvidia', unused: 'NVIDIA RTX 4060' });
  render(<MachineCard machine={broken} />);
  screen.getByRole('heading', { name: 'NVIDIA RTX 4060' });
  screen.getByText('AMD Ryzen 9');
  expect(nameOf(new Machine({ cpu: 'AMD Ryzen 9', gpu: 'RX 7600', unused: 'GTX 1060' }))).toBe('RX 7600');
  expect(nameOf(new Machine({ cpu: 'AMD Ryzen 9' }))).toBe('AMD Ryzen 9');
});

test('a card shows the memory it is sold with', () => {
  const MiB = 1024 ** 2;
  expect([97306, 12227, 8188, 10240, 11264].map((size) => formatCardMemory(size * MiB).replace(/\s/, ' '))).toEqual(['96 GB', '12 GB', '8 GB', '10 GB', '11 GB']);
});

test('a model whose own engine failed steps back behind the usual one and can only be deleted', async () => {
  const family = { family: 'big' };
  view(model('Lớn', { ...family, best_for: ['chat'] }), model('Lớn Basalt', { ...family, installed: true, own_engine: true, broken: true }));
  await show();
  fireEvent.click(card('Lớn').getByRole('button', { name: 'Nâng cao' }));
  card('Lớn').getByText('Không chạy được trên máy này nên app dùng mức khác');
  expect(card('Lớn').queryByRole('button', { name: 'Dùng cho trò chuyện' })).toBeNull();
  card('Lớn').getByRole('button', { name: /Xoá/ });
});

test('a family shows the level that runs well, not the first one that only runs slowly', async () => {
  const family = { family: 'big' };
  const runs = (status: Status, need: number) => ({ ...family, fit: new Result({ status, need, reasons: [] }) });
  view(model('Lớn Q4', runs(Status.Slow, 20)), model('Lớn Q3', runs(Status.Ready, 17)), model('Lớn Q6', runs(Status.Locked, 29)));
  await show();
  card('Lớn Q3').getByRole('button', { name: 'Nâng cao' });
});

test('a family that cannot run here names the machine for its lightest level', async () => {
  const locked = (need: number, gpu: number) => ({ family: 'big', fit: new Result({ status: Status.Locked, need, reasons: [], lowest: new Lowest({ gpu }) }) });
  view(model('Lớn Q4', locked(20, 24)), model('Lớn Q3', locked(17, 20)));
  await show();
  card('Lớn Q3').getByText(/20 GB/);
});

test('a model with a part in RAM says so, and gives way to a level that fits on the card', async () => {
  const partly = new Result({ status: Status.Ready, expert_layers: 11, in_ram: 4 * GiB, need: 10 * GiB, reasons: [{ code: 'experts_in_ram', values: { size: 4 * GiB } }] });
  expect(tellFit(partly).replace(/\u00a0/g, ' ')).toBe('Chạy trên card đồ hoạ, một phần ở RAM. Khoảng 4 GB nằm ở RAM nên chậm hơn khi nằm trọn trên card.');
  view(model('Lớn Q4', { family: 'big', fit: partly }), model('Lớn Q3', { family: 'big' }), model('Vừa', { fit: partly }));
  await show();
  card('Lớn Q3').getByRole('img', { name: /Chạy tốt/ });
  card('Vừa').getByRole('img', { name: /một phần ở RAM/ });
});
