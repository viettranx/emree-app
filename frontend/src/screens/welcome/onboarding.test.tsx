import { act, fireEvent, render, screen } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { AppInfo, ChatService, DriverService, FFmpegService, ModelsService, SettingsService, SystemService, TranslateService, VCService } from '../../api/localai/internal/api';
import { Progress, State } from '../../api/localai/internal/downloads';
import { Lowest, Result, Status } from '../../api/localai/internal/fit';
import { Machine, Model, View } from '../../api/localai/internal/models';
import { App } from '../../app';
import { startersOf } from './starters';

vi.mock('../../api/localai/internal/api/systemservice');
vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/driverservice');
vi.mock('../../api/localai/internal/api/ffmpegservice');
vi.mock('../../api/localai/internal/api/modelsservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/translateservice');
vi.mock('../../api/localai/internal/api/vcservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const model = (name: string, size: number, more: Partial<Model> = {}) =>
  new Model({ id: name, family: name, name, size, tier: 2, roles: ['chat'], offered: true, starter: true, best_for: [], used_for: [], chosen_for: [], fit: new Result({ status: Status.Ready, reasons: [] }), ...more });
const tooBig = new Result({ status: Status.Locked, reasons: [], lowest: new Lowest({ mac: 24, gpu: 16 }) });
const best = { best_for: ['chat'] };
const view = (...models: Model[]) => vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View({ machine: new Machine({ cpu: 'Chip', disk_free: 1e12 }), engine_ready: true, models })));
const button = (name: string | RegExp) => screen.findByRole('button', { name });
let tell: (progress: Progress) => void;

beforeEach(() => {
  vi.clearAllMocks();
  const handlers = new Map<string, (event: { data: unknown }) => void>();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: never) => (handlers.set(name, handle), () => {})) as never);
  tell = (data) => act(() => handlers.get('download.progress')?.({ data }));
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => answer(new AppInfo({ name: 'App', version: '1', os: 'windows' })));
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': false }));
  vi.mocked(SettingsService.Set).mockImplementation(() => answer(true));
  vi.mocked(ModelsService.Download).mockImplementation(() => answer(true));
  vi.mocked(FFmpegService.Status).mockImplementation(() => answer({ ready: true, fetching: false, size: 1, done: 0 }));
  vi.mocked(DriverService.Status).mockImplementation(() => answer({ state: '', can_install: true, least: 580 }));
  vi.mocked(VCService.Status).mockImplementation(() => answer({ missing: false, state: '', size: 19e6, done: 0 }));
});

test('the app opens only after a model to chat with is on the machine', async () => {
  view(model('Vừa', 7e9, best), model('Lớn', 15e9, { fit: tooBig }));
  render(<App />);
  fireEvent.click(await button('Bắt đầu'));
  fireEvent.click(await button('Tiếp tục'));
  expect(screen.getByText('Cần Mac 24 GB hoặc card đồ hoạ 16 GB')).toBeTruthy();
  expect((screen.getByRole('radio', { name: /Lớn/ }) as HTMLInputElement).disabled).toBe(true);
  fireEvent.click(await button(/Tải về/));
  expect(ModelsService.Download).toHaveBeenCalledWith('Vừa');

  tell(new Progress({ id: 'Vừa', state: State.Running, bytes_done: 1, bytes_total: 2 }));
  expect(((await button('Vào app')) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.queryByRole('navigation')).toBeNull();

  // The answer about what is installed takes a moment. Until then the download stays on screen: no way back to the choice.
  let arrive = () => {};
  const after = new View({ machine: new Machine({ cpu: 'Chip', disk_free: 1e12 }), engine_ready: true, models: [model('Vừa', 7e9, { ...best, installed: true, used_for: ['chat'] })] });
  vi.mocked(ModelsService.GetModels).mockImplementation(() => new Promise((done) => (arrive = () => done({ ok: true, data: after, error: null } as never))) as never);
  tell(new Progress({ id: 'Vừa', state: State.Checking, bytes_done: 2, bytes_total: 2 }));
  tell(new Progress({ id: 'Vừa', state: State.Done, bytes_done: 2, bytes_total: 2 }));
  expect(screen.queryByRole('radio', { name: /Vừa|Lớn/ })).toBeNull();
  expect(screen.getByText('Đang chuẩn bị Vừa')).toBeTruthy();
  const panel = screen.getByRole('progressbar');
  await act(async () => arrive());
  expect(screen.getByRole('progressbar')).toBe(panel);
  await screen.findByText('Đã có trên máy');
  fireEvent.click(await button('Vào app'));
  expect(await screen.findByRole('navigation', { name: 'Điều hướng chính' })).toBeTruthy();
  expect(SettingsService.Set).toHaveBeenCalledWith('app.welcomed', true);
});

test('a translation model alone does not open the app or the chat', async () => {
  view(model('Dịch', 5e9, { roles: ['translate'], starter: false, installed: true }), model('Vừa', 7e9, best));
  render(<App />);
  fireEvent.click(await button('Bắt đầu'));
  fireEvent.click(await button('Tiếp tục'));
  expect(screen.queryByRole('button', { name: 'Vào app' })).toBeNull();
});

test('without a chat model there is no box to write in', async () => {
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': true }));
  view(model('Vừa', 7e9, best));
  render(<App />);
  await screen.findByText('Bước đầu tiên: tải mô hình cho máy này');
  fireEvent.click(await button('Trò chuyện'));
  expect(await screen.findByText('Cần có một mô hình trò chuyện')).toBeTruthy();
  expect(screen.queryByRole('textbox')).toBeNull();
});

test('the short list goes from the lightest over the suggestion to what is too big', () => {
  const names = (models: Model[]) => models.map(({ name }) => name).join(' ');
  const { shown, all } = startersOf([
    model('26', 15e9, { fit: tooBig }), model('31', 18e9, { fit: tooBig }), model('12', 7e9, best), model('e4', 6e9), model('e2', 4.3e9),
    model('g27', 17e9, { fit: tooBig }), model('g12', 8e9), model('g4', 3.3e9), model('khác', 2e9, { starter: false }), model('thiếu', 1e9, { offered: false }),
  ]);
  expect(names(shown)).toBe('g4 e4 12 g12 26 g27');
  expect(names(all)).toBe('g4 e2 e4 12 g12 26 g27 31');
});

const machineStep = async (machine: Partial<Machine>, engine_ready = true, models = [model('Vừa', 7e9, best)]) => {
  vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View({ machine: new Machine({ cpu: 'Chip', disk_free: 1e12, ...machine }), engine_ready, models })));
  render(<App />);
  fireEvent.click(await button('Bắt đầu'));
};

test('a card without a driver gets one, and the app waits for the restart', async () => {
  await machineStep({ unused: 'card NVIDIA', vendor: 'nvidia', driver: 'missing' });
  expect(await screen.findByText('Còn một bước để máy chạy nhanh')).toBeTruthy();
  expect(await button('Để sau, dùng tạm')).toBeTruthy();
  let end = () => {};
  vi.mocked(DriverService.Install).mockImplementation(() => new Promise((done) => (end = () => done({ ok: true, data: true, error: null } as never))) as never);
  fireEvent.click(await button('Cài driver'));
  expect(DriverService.Install).not.toHaveBeenCalled();
  const dialog = await screen.findByRole('dialog');
  fireEvent.click([...dialog.querySelectorAll('button')].find((one) => one.textContent === 'Cài driver') as HTMLElement);
  expect(((await button('Tiếp tục')) as HTMLButtonElement).disabled).toBe(true);
  vi.mocked(DriverService.Status).mockImplementation(() => answer({ state: 'restart', can_install: true, least: 580 }));
  await act(async () => end());
  expect(await button('Khởi động lại máy')).toBeTruthy();
  expect(DriverService.Reboot).not.toHaveBeenCalled();
});

test.each([
  ['refused', false, /mật khẩu của người quản trị máy/, true],
  ['blocked', true, /Secure Boot đang chặn/, false],
  ['blocked', false, /vẫn chưa chạy\. Bạn nhờ/, false],
])('a driver that is %s says why, and the app can be used without it', async (state, secure_boot, words, again) => {
  vi.mocked(DriverService.Status).mockImplementation(() => answer({ state, can_install: true, least: 580, secure_boot }));
  await machineStep({ unused: 'card NVIDIA', vendor: 'nvidia', driver: 'missing' });
  expect(await screen.findByText(words)).toBeTruthy();
  expect(!!screen.queryByRole('button', { name: 'Thử lại' })).toBe(again);
  expect(screen.queryByRole('button', { name: 'Khởi động lại máy' })).toBeNull();
  expect(((await button('Để sau, dùng tạm')) as HTMLButtonElement).disabled).toBe(false);
});

test('nobody goes on without the engine', async () => {
  await machineStep({}, false);
  expect(await screen.findByText('App bị thiếu tệp')).toBeTruthy();
  expect(((await button('Tiếp tục')) as HTMLButtonElement).disabled).toBe(true);
});

test('nobody goes on without the libraries of Microsoft, and the app installs them', async () => {
  const vc = (missing: boolean, state = '') => vi.mocked(VCService.Status).mockImplementation(() => answer({ missing, state, size: 19e6, done: 0 }));
  vc(true);
  await machineStep({});
  expect(await screen.findByText('Còn một bước nữa là dùng được')).toBeTruthy();
  expect(((await button('Tiếp tục')) as HTMLButtonElement).disabled).toBe(true);
  vc(true, 'refused');
  vi.mocked(VCService.Install).mockImplementation(() => Promise.resolve({ ok: false, data: false, error: { code: 'vc_not_installed', message_vi: 'x' } }) as never);
  fireEvent.click(await button(/^Cài/));
  expect(await screen.findByText(/nhờ người quản trị máy/)).toBeTruthy();
  vc(false);
  vi.mocked(VCService.Install).mockImplementation(() => answer(true));
  fireEvent.click(await button('Thử lại'));
  expect(await screen.findByText('Máy đã có đủ những gì app cần')).toBeTruthy();
  expect(((await button('Tiếp tục')) as HTMLButtonElement).disabled).toBe(false);
});

test('the faster engine is an offer, and takes the place of the usual form only when asked for', async () => {
  const usual = model('Lớn', 15e9, { family: 'big', ...best });
  const fast = model('Lớn Basalt', 19e9, { family: 'big', own_engine: true, starter: false });
  await machineStep({ gpu: 'NVIDIA GeForce RTX 5090', vendor: 'nvidia' }, true, [usual, fast]);
  expect(await screen.findByText('Máy đã có đủ những gì app cần')).toBeTruthy();
  fireEvent.click(await button('Dùng Basalt'));
  fireEvent.click(await button('Tiếp tục'));
  expect(screen.queryByRole('radio', { name: /^Lớn 15/ })).toBeNull();
  fireEvent.click(await button(/Tải về/));
  expect(ModelsService.Download).toHaveBeenCalledWith('Lớn Basalt');
});

test('a faster engine that is never recommended is not offered at the first start', async () => {
  const usual = model('Lớn', 15e9, { family: 'big', ...best });
  await machineStep({ gpu: 'NVIDIA RTX Spark N1X', vendor: 'nvidia' }, true, [usual, model('Lớn Basalt', 19e9, { family: 'big', own_engine: true, starter: false, listed: true })]);
  expect(await screen.findByText('Máy đã có đủ những gì app cần')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Dùng Basalt' })).toBeNull();
});

test('Qwen4 is shown beside the suggested Gemma where it runs, at one level, and not at all where it does not', () => {
  const gemma = model('g26', 15e9, { family: 'gemma-4-26b', ...best });
  const heavy = model('g31', 19e9, { family: 'gemma-4-31b' });
  const qwen = (name: string, size: number, fit: Result, more: Partial<Model> = {}) => model(name, size, { family: 'qwen4-35b', fit, ...more });
  const good = new Result({ status: Status.Ready, reasons: [] });
  const partly = new Result({ status: Status.Ready, reasons: [], expert_layers: 3 });
  const slow = new Result({ status: Status.Slow, reasons: [] });
  const names = (...more: Model[]) => {
    const starters = startersOf([gemma, ...more, heavy]);
    expect(starters.best?.name).toBe('g26');
    return starters.shown.map(({ name }) => name);
  };
  expect(names(qwen('q4', 33e9, good), qwen('q3', 30e9, good))).toEqual(['g26', 'g31', 'q4']);
  expect(names(qwen('q4', 33e9, partly), qwen('q3', 30e9, good))).toEqual(['g26', 'g31', 'q3']);
  expect(names(qwen('basalt', 35e9, good, { own_engine: true }), qwen('q4', 33e9, good))).toEqual(['g26', 'g31', 'basalt']);
  expect(names(qwen('q4', 33e9, slow), qwen('q3', 30e9, tooBig))).toEqual(['g26', 'g31']);
});
