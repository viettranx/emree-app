import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { Site, Source, Step, StepState } from '../../api/localai/internal/agent';
import { BotsService, ChatService, SettingsService, WebAccess, WebService } from '../../api/localai/internal/api';
import { Access, Bot } from '../../api/localai/internal/bots';
import { Message, Session, State, WebState } from '../../api/localai/internal/workflows/chat';
import { ToastProvider } from '../../components/toast';
import { SettingsProvider } from '../../lib/settings-context';
import { BotsProvider } from '../bots/bots-context';
import { ModelsProvider } from '../models/models-context';
import { ChatProvider } from './chat-context';
import { ChatScreen } from './chat-screen';
import { readableAddress } from './web-step-text';

vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/botsservice');
vi.mock('../../api/localai/internal/api/webservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const at = '2026-12-24T20:41:00+07:00';
const page = (host: string, title = host) => new Site({ host, title, url: `https://${host}/a` });
const web = (n: number, state: StepState, more: Partial<Step>) => new Step({ n, state, tool: 'web_search', query: 'RTX 5070', ...more });
const asked = new Message({ seq: 1, role: 'user', state: State.Done, text: 'Tìm giúp', created_at: at });
const reply = (state: State, more: Partial<Message> = {}) => new Message({ seq: 2, role: 'assistant', state, seen_from: 1, created_at: at, ...more });

let send: (name: string, data: unknown) => void;
const load = (message: Message) => vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, message]));
const settings = (more: object = {}) => vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'web.enabled': true, 'web.explained': false, 'web.on_in_new_chats': false, ...more }));
const rights = (on: boolean, sites: string[] = []) => vi.mocked(ChatService.GetWeb).mockImplementation(() => answer(new WebState({ session: 's', on, sites })));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(SettingsService.Set).mockImplementation(() => answer(true));
  const handlers = new Map<string, (event: { data: unknown }) => void>();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: never) => (handlers.set(name, handle), () => {})) as never);
  send = (name, data) => act(() => handlers.get(name)?.({ data }));
  settings();
  rights(false);
  load(reply(State.Done, { text: 'Xong' }));
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([new Session({ id: 's', title: 'Tìm', bot: 'assistant', updated_at: at })]));
  vi.mocked(BotsService.ListBots).mockImplementation(() => answer([new Bot({ id: 'assistant', name: 'Trợ lý', access: Access.Write })]));
  vi.mocked(ChatService.SetWeb).mockImplementation(() => answer(true));
  vi.mocked(ChatService.AnswerStep).mockImplementation(() => answer(true));
  vi.mocked(WebService.GetWebAccess).mockImplementation(() => answer(new WebAccess({ groups: [{ id: 'news', sites: [{ host: 'vnexpress.net', subdomains: true }] }] })));
});

const show = (session: string | null) => render(
  <ToastProvider><SettingsProvider><ModelsProvider><BotsProvider><ChatProvider>
    <ChatScreen session={session} think={false} onThink={() => {}} onOpened={() => {}} onEditBot={() => {}} />
  </ChatProvider></BotsProvider></ModelsProvider></SettingsProvider></ToastProvider>,
);
const globe = () => screen.findByRole<HTMLButtonElement>('button', { name: 'Dùng web' });
const lit = async () => (await globe()).getAttribute('aria-pressed');
const write = (text: string) => {
  const field = screen.getByRole('textbox');
  field.textContent = text;
  fireEvent.input(field);
  fireEvent.keyDown(field, { key: 'Enter' });
};
const sentWeb = () => vi.mocked(ChatService.SendMessage).mock.calls.map((call) => call[4]);

test('the globe is not there while the web is switched off in the settings', async () => {
  settings({ 'web.enabled': false });
  show('s');
  await screen.findByText('Xong');
  await waitFor(() => expect(SettingsService.GetAll).toHaveBeenCalled());
  expect(screen.queryByRole('button', { name: 'Dùng web' })).toBeNull();
});

test('the globe is explained once, and goes off again with everything that was allowed', async () => {
  show('s');
  await waitFor(async () => expect((await globe()).disabled).toBe(false));
  fireEvent.click(await globe());
  expect(ChatService.SetWeb).not.toHaveBeenCalledWith('s', false);
  await waitFor(() => expect(ChatService.SetWeb).toHaveBeenCalledWith('s', true));
  expect(await lit()).toBe('true');
  fireEvent.click(screen.getByRole('button', { name: 'Đã hiểu' }));
  await waitFor(() => expect(SettingsService.Set).toHaveBeenCalledWith('web.explained', true));
  send('chat.web', { session: 's', on: true, sites: ['techpowerup.com'] });
  fireEvent.click(await globe());
  await waitFor(() => expect(ChatService.SetWeb).toHaveBeenLastCalledWith('s', false));
  expect(screen.queryByRole('button', { name: 'Trang web được mở' })).toBeNull();
  fireEvent.click(await globe());
  await waitFor(() => expect(ChatService.SetWeb).toHaveBeenCalledTimes(3));
  expect(screen.queryByRole('button', { name: 'Đã hiểu' })).toBeNull();
});

test('a refused change of the globe goes back to what Go says', async () => {
  vi.mocked(ChatService.SetWeb).mockImplementation(() => Promise.resolve({ ok: false, data: false, error: { code: 'x', message_vi: 'Chưa lưu được.' } }) as never);
  show('s');
  await waitFor(async () => expect((await globe()).disabled).toBe(false));
  fireEvent.click(await globe());
  expect((await screen.findByRole('alert')).textContent).toBe('Chưa lưu được.');
  await waitFor(async () => expect(await lit()).toBe('false'));
});

test('a new conversation follows the setting, and is sent with the globe as it is drawn', async () => {
  settings({ 'web.on_in_new_chats': true });
  vi.mocked(ChatService.SendMessage).mockImplementation(() => answer({ session: 'n', seq: 2 }));
  show(null);
  await waitFor(async () => expect(await lit()).toBe('true'));
  write('Chào');
  await waitFor(() => expect(sentWeb()).toEqual([true]));
  fireEvent.click(await globe());
  expect(ChatService.SetWeb).not.toHaveBeenCalled(); // Go does not know this conversation yet
  write('Chào');
  await waitFor(() => expect(sentWeb()).toEqual([true, false]));
});

test('a message waits for the globe it has to be sent with', async () => {
  let tell = (_: never) => {};
  vi.mocked(ChatService.GetWeb).mockReturnValue(new Promise((resolve) => (tell = resolve)) as never);
  vi.mocked(ChatService.SendMessage).mockImplementation(() => answer({ session: 's', seq: 4 }));
  show('s');
  await screen.findByText('Xong');
  write('Tiếp');
  expect(ChatService.SendMessage).not.toHaveBeenCalled();
  await act(async () => tell(await answer(new WebState({ session: 's', on: true }))));
  await waitFor(() => expect(sentWeb()).toEqual([true]));
});

test('the three answers of a search, and the globe that lights up when Go says so', async () => {
  load(reply(State.Writing));
  show('s');
  await screen.findByRole('button', { name: 'Dừng trả lời' });
  send('chat.step', { session: 's', seq: 2, step: web(1, StepState.Waiting, { reason: 'after_files', query: '<b>giá thép</b>' }) });
  const card = within(screen.getByRole('region', { name: 'Cho trợ lý tìm trên web nhé?' }));
  expect(card.getByText('<b>giá thép</b>')).toBeTruthy();
  expect(card.getByText(/đã đọc tệp của bạn/)).toBeTruthy();
  for (const [name, said] of [['Từ chối', 'no'], ['Chỉ lần này', 'once'], ['Cho phép trong cuộc trò chuyện này', 'chat']]) {
    await act(async () => void fireEvent.click(card.getByRole('button', { name: name! })));
    expect(vi.mocked(ChatService.AnswerStep).mock.lastCall).toEqual(['s', 2, 1, said]);
  }
  expect(await lit()).toBe('false');
  send('chat.web', { session: 's', on: true, sites: [] });
  expect(await lit()).toBe('true');
});

test('an address the assistant made up is shown whole, also what its signs mean', () => {
  expect(readableAddress('https://a.vn/x?q=l%C6%B0%C6%A1ng%20H%C3%B9ng%0A%E2%80%AE')).toBe('https://a.vn/x?q=lương Hùng\ufffd\ufffd');
  expect(readableAddress('https://a.vn/%FF')).toBeNull();
  expect(readableAddress('https://a.vn/x')).toBeNull();
});

test('only numbers of pages that were read become buttons, and they open through Go', async () => {
  const sources = [new Source({ n: 1, ...page('nvidia.com', '<img src=x>GeForce') })];
  load(reply(State.Done, { text: 'GDDR7 [1], 250 W [2]. `a[1]`\n\n[1]: https://evil.example', steps: [web(1, StepState.Done, { sites: [page('nvidia.com')], total: 1 })], sources }));
  vi.mocked(ChatService.OpenSource).mockImplementation(() => answer(true));
  const { container } = show('s');
  const buttons = await screen.findAllByRole('button', { name: /^Nguồn 1: <img src=x>GeForce, nvidia\.com/ });
  expect(buttons).toHaveLength(2); // the mark and the line below the answer
  expect(container.textContent).toContain('250 W [2]');
  expect(container.querySelector('a, main img[src="x"], [href]')).toBeNull();
  await act(async () => void fireEvent.click(buttons[0]!));
  expect(ChatService.OpenSource).toHaveBeenCalledWith('s', 2, 1);
});

test('empty lines before a step are no bubble', async () => {
  load(reply(State.Done, { text: 'Xong.', steps: [new Step({ ...web(1, StepState.Done, { sites: [], total: 0 }), text: '\n\n' })] }));
  const { container } = show('s');
  await screen.findByText('Xong.');
  expect([...container.querySelectorAll('.shadow-sm')].filter((one) => !one.textContent?.trim())).toEqual([]);
});

test('a figure that was not found is marked once the answer is finished', async () => {
  load(reply(State.Done, { text: 'Hết 711.000 đ [1]', doubts: ['711.000'] }));
  show('s');
  expect((await screen.findByText('711.000')).dataset.tip).toBe('Con số này em không thấy trong tài liệu đã đọc');
});

test('one website can be kept for good or taken back, also while the globe is off', async () => {
  rights(false, ['m.vnexpress.net', 'techpowerup.com']);
  vi.mocked(WebService.AllowSite).mockImplementation(() => answer(true));
  vi.mocked(ChatService.ForgetSite).mockImplementation(() => answer(true));
  show('s');
  fireEvent.click(await screen.findByRole('button', { name: 'Trang web được mở' }));
  const box = within(screen.getByRole('dialog', { name: 'Trang web được mở' }));
  await box.findByRole('img', { name: 'Trang này luôn được phép' });
  await act(async () => void fireEvent.click(box.getByRole('button', { name: 'Luôn cho phép techpowerup.com' })));
  expect(WebService.AllowSite).toHaveBeenCalledWith('techpowerup.com', false);
  await act(async () => void fireEvent.click(box.getByRole('button', { name: 'Không cho mở techpowerup.com nữa' })));
  expect(ChatService.ForgetSite).toHaveBeenCalledWith('s', 'techpowerup.com');
  expect(box.queryByText('techpowerup.com')).toBeNull();
  expect(document.activeElement?.textContent).toBe('Quản lý trang web');
});

test('who said no can still allow it, which asks the question again', async () => {
  load(reply(State.Done, { text: 'Chưa tìm', steps: [web(1, StepState.Denied, { reason: 'off' })] }));
  vi.mocked(ChatService.RetryAnswer).mockImplementation(() => answer({ session: 's', seq: 2 }));
  show('s');
  fireEvent.click(await screen.findByRole('button', { name: 'Cho phép tìm trên web' }));
  await waitFor(() => expect(ChatService.RetryAnswer).toHaveBeenCalledWith('s', false));
  expect(vi.mocked(ChatService.SetWeb).mock.invocationCallOrder[0]).toBeLessThan(vi.mocked(ChatService.RetryAnswer).mock.invocationCallOrder[0]!);
});

test('an address inside the network is barred, and says why at once', async () => {
  load(reply(State.Done, { text: 'Không mở', steps: [web(1, StepState.Failed, { tool: 'web_read', code: 'web_local', url: 'http://192.168.1.1' })] }));
  show('s');
  expect(await screen.findByText('Không được phép mở')).toBeTruthy();
  expect(screen.getByText('192.168.1.1')).toBeTruthy();
  expect(screen.getByText(/địa chỉ trong mạng nội bộ/)).toBeTruthy();
});
