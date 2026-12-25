import { act, createEvent, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { App } from '../../app';
import { AppInfo, BotsService, ChatService, FilesService, Folder, ModelsService, SettingsService, SystemService, TranslateService } from '../../api/localai/internal/api';
import { Step, StepState } from '../../api/localai/internal/agent';
import { Access, Bot } from '../../api/localai/internal/bots';
import { Mode, State as FolderState } from '../../api/localai/internal/files';
import { Model, View } from '../../api/localai/internal/models';
import { Message, Session, State } from '../../api/localai/internal/workflows/chat';

vi.mock('../../api/localai/internal/api/systemservice');
vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/botsservice');
vi.mock('../../api/localai/internal/api/filesservice');
vi.mock('../../api/localai/internal/api/modelsservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/translateservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (message_vi: string) => Promise.resolve({ ok: false, data: null, error: { code: 'x', message_vi } }) as never;
const at = '2026-12-22T09:14:00+07:00';
const lan = new Bot({ id: 'lan', name: 'Cô Lan', avatar: 'person-f-09', soul: 'Bạn dịch.', access: Access.None });

let send: (name: string, data: unknown) => void;

beforeEach(() => {
  vi.clearAllMocks();
  const handlers = new Map<string, Set<(event: { data: unknown }) => void>>();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: never) => {
    const all = handlers.get(name) ?? new Set();
    handlers.set(name, all.add(handle));
    return () => all.delete(handle);
  }) as never);
  send = (name, data) => act(() => handlers.get(name)?.forEach((handle) => handle({ data })));

  const model = new Model({ id: 'm', family: 'm', name: 'Mô hình thử', quant: 'Q4_K_M', installed: true, roles: ['chat'], used_for: ['chat'] });
  vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View({ models: [model], engine_ready: true })));
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => answer(new AppInfo({ name: 'App thử', version: '1', os: 'windows', problem: null })));
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': true, 'ui.theme': 'light', 'network.offline_mode': false }));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([new Session({ id: 's', title: 'Hợp đồng thuê', bot: 'lan', updated_at: at })]));
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([]));
  vi.mocked(BotsService.ListBots).mockImplementation(() => answer([new Bot({ id: 'assistant', name: 'Trợ lý', avatar: 'assistant' }), lan]));
  vi.mocked(BotsService.ListTemplates).mockImplementation(() => answer([]));
});

const menu = async (name: string) => fireEvent.click(await within(await screen.findByRole('navigation', { name: 'Điều hướng chính' })).findByRole('button', { name }));
const press = async (name: string) => fireEvent.click(await screen.findByRole('button', { name }));
const nameField = () => screen.getByRole<HTMLInputElement>('textbox', { name: 'Tên trợ lý' });
const edit = async () => {
  render(<App />);
  await menu('Trợ lý');
  await press('Sửa Cô Lan');
};

test('an unsaved assistant is not left without asking', async () => {
  await edit();
  fireEvent.change(nameField(), { target: { value: 'Cô Lan mới' } });

  await menu('Trò chuyện');
  await press('Sửa tiếp');
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  expect(nameField().value).toBe('Cô Lan mới');

  // A save that fails keeps the page and what was written.
  vi.mocked(BotsService.SaveBot).mockImplementation(() => refusal('Ổ đĩa đầy.'));
  fireEvent.click(await screen.findByRole('button', { name: 'Hợp đồng thuê' }));
  await press('Lưu và thoát');
  expect(await screen.findByText('Ổ đĩa đầy.')).toBeTruthy();
  expect(nameField().value).toBe('Cô Lan mới');

  vi.mocked(BotsService.SaveBot).mockImplementation(() => answer(lan));
  await menu('Trò chuyện');
  await press('Lưu và thoát');
  await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Tên trợ lý' })).toBeNull());
  expect(vi.mocked(BotsService.SaveBot).mock.lastCall?.[0]).toMatchObject({ id: 'lan', name: 'Cô Lan mới' });
});

test('changes can be given up, and without changes nothing is asked', async () => {
  await edit();
  await press('Quay lại');
  await press('Sửa Cô Lan');
  fireEvent.change(nameField(), { target: { value: 'Khác' } });
  await press('Quay lại');
  await press('Không lưu');
  expect(await screen.findByRole('button', { name: 'Sửa Cô Lan' })).toBeTruthy();
  expect(BotsService.SaveBot).not.toHaveBeenCalled();
});

test('what it may open is a change like any other, and at least one picked folder stays', async () => {
  const folder = (id: string, name: string) => new Folder({ id, name, mode: Mode.ReadWrite, state: FolderState.OK });
  vi.mocked(FilesService.CheckGrants).mockImplementation(() => answer([folder('1', 'Hợp đồng'), folder('2', 'Báo giá')]));
  vi.mocked(BotsService.SaveBot).mockImplementation(() => answer(lan));
  await edit();
  const save = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Lưu trợ lý' });
  expect(save().disabled).toBe(true);
  fireEvent.click(screen.getByRole('radio', { name: 'Đọc và sửa' }));
  expect(save().disabled).toBe(false);
  fireEvent.click(screen.getByRole('radio', { name: 'Không mở' }));
  expect(save().disabled).toBe(true);

  fireEvent.click(screen.getByRole('radio', { name: 'Chỉ đọc' }));
  fireEvent.click(await screen.findByRole('radio', { name: 'Chỉ thư mục bạn chọn' }));
  fireEvent.click(screen.getByRole('checkbox', { name: /Hợp đồng/ }));
  expect(screen.getByRole<HTMLButtonElement>('checkbox', { name: /Báo giá/ }).disabled).toBe(true);
  fireEvent.click(save());
  await waitFor(() => expect(vi.mocked(BotsService.SaveBot).mock.lastCall?.[0]).toMatchObject({ access: 'read', folders: ['2'] }));
});

test('a new conversation goes to the chosen assistant, an old one stays with its own', async () => {
  vi.mocked(ChatService.SendMessage).mockImplementation(() => refusal('Thử thôi.'));
  render(<App />);
  await menu('Trò chuyện');
  const write = async (to: string) => {
    const field = await screen.findByRole('textbox', { name: 'Tin nhắn' });
    expect(field.getAttribute('aria-placeholder')).toBe(`Nhắn cho ${to}…`);
    field.textContent = 'Chào';
    fireEvent.input(field);
    fireEvent.keyDown(field, { key: 'Enter' });
  };
  const sent = () => vi.mocked(ChatService.SendMessage).mock.calls.map(([session, bot]) => [session, bot]);

  fireEvent.click(await screen.findByRole('radio', { name: 'Cô Lan' }));
  await write('Cô Lan');
  await waitFor(() => expect(sent()).toEqual([['', 'lan']]));

  fireEvent.click(screen.getByRole('radio', { name: 'Trợ lý' }));
  fireEvent.click(screen.getByRole('button', { name: 'Hợp đồng thuê' }));
  await write('Cô Lan');
  await waitFor(() => expect(sent().at(-1)).toEqual(['s', 'lan']));
});

test('the test panel asks the draft, shows the answer as it comes and remembers the talk', async () => {
  let finish = (_: never) => {};
  vi.mocked(BotsService.TryBot).mockImplementation(() => new Promise((resolve) => (finish = resolve)) as never);
  await edit();
  const panel = within(screen.getByRole('complementary', { name: 'Thử ngay' }));
  const field = await panel.findByRole('textbox');
  fireEvent.change(nameField(), { target: { value: 'Cô Lan mới' } });
  fireEvent.change(field, { target: { value: 'Dịch câu này' } });

  // The Enter that ends a composed word, as browsers and as Safari tell it.
  fireEvent.keyDown(field, { key: 'Enter', isComposing: true });
  fireEvent(field, createEvent.keyDown(field, { key: 'Enter', keyCode: 229 }));
  expect(BotsService.TryBot).not.toHaveBeenCalled();
  fireEvent.keyDown(field, { key: 'Enter' });
  await waitFor(() => expect(BotsService.TryBot).toHaveBeenCalledTimes(1));
  const [key, bot, turns] = vi.mocked(BotsService.TryBot).mock.calls[0]!;
  expect(bot?.name).toBe('Cô Lan mới');
  expect(turns).toMatchObject([{ role: 'user', text: 'Dịch câu này' }]);

  send('chat.delta', { session: 'someone-else', seq: 2, n: 1, text: 'Không phải', thinking: '' });
  send('chat.delta', { session: key, seq: 2, n: 1, text: 'Em có thể', thinking: '' });
  expect(await panel.findByText(/Em có thể/)).toBeTruthy();
  expect(panel.queryByText(/Không phải/)).toBeNull();

  // A change is asked for here with the same card, under the name of this trial.
  vi.mocked(ChatService.AnswerStep).mockImplementation(() => answer(true));
  send('chat.step', { session: key, seq: 2, step: new Step({ n: 1, tool: 'create_file', state: StepState.Waiting, path: 'Local AI/a.txt', after: 'Chào', text: 'Em có thể' }) });
  fireEvent.click(panel.getByRole('button', { name: 'Đồng ý' }));
  expect(ChatService.AnswerStep).toHaveBeenCalledWith(key, 2, 1, 'once');
  await act(async () => {});
  fireEvent.click(panel.getByRole('button', { name: 'Dừng trả lời' }));
  expect(ChatService.StopAnswer).toHaveBeenCalledWith(key);
  await act(async () => finish(await answer(new Message({ seq: 2, role: 'assistant', state: State.Done, text: 'Em có thể viết.', created_at: at }))));
  expect(await panel.findByText('Em có thể viết.')).toBeTruthy();

  fireEvent.change(field, { target: { value: 'Câu nữa' } });
  fireEvent.keyDown(field, { key: 'Enter' });
  await waitFor(() => expect(BotsService.TryBot).toHaveBeenCalledTimes(2));
  const second = vi.mocked(BotsService.TryBot).mock.calls[1]!;
  expect(second[0]).not.toBe(key);
  expect(second[2]?.map(({ text }) => text)).toEqual(['Dịch câu này', 'Em có thể viết.', 'Câu nữa']);
  await act(async () => finish(await refusal('App đang viết một câu trả lời.')));
  expect((await panel.findByRole('alert')).textContent).toBe('App đang viết một câu trả lời.');
  expect(field).toHaveProperty('value', 'Câu nữa');
});
