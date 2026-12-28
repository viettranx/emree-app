import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { ChatService } from '../../api/localai/internal/api';
import { Message, Session, State } from '../../api/localai/internal/workflows/chat';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { SettingsProvider } from '../../lib/settings-context';
import { BotsProvider } from '../bots/bots-context';
import { ModelsProvider } from '../models/models-context';
import { ChatProvider } from './chat-context';
import { ChatScreen } from './chat-screen';
import { ChatStore } from './chat-store';
import { Markdown } from './markdown';

vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/botsservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (message_vi: string) => Promise.resolve({ ok: false, data: { session: '', seq: 0 }, error: { code: 'chat_busy', message_vi } }) as never;
const at = '2026-12-22T09:14:00+07:00';
const asked = new Message({ seq: 1, role: 'user', state: State.Done, text: 'Chào', created_at: at });
const reply = (state: State, text = '') => new Message({ seq: 2, role: 'assistant', state, text, seen_from: 1, created_at: at });
const delta = (n: number, text: string) => ({ session: 's', seq: 2, n, text, thinking: '', calling: '' });

let send: (name: string, data: unknown) => void;

beforeEach(() => {
  vi.clearAllMocks();
  const handlers = new Map<string, (event: { data: unknown }) => void>();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: never) => (handlers.set(name, handle), () => {})) as never);
  send = (name, data) => act(() => handlers.get(name)?.({ data }));
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([new Session({ id: 's', title: 'Chào', updated_at: at })]));
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Writing)]));
});

const show = (session: string | null, onOpened = vi.fn()) => {
  const page = (id: string | null) => (
    <ToastProvider>
      <ConfirmProvider>
        <SettingsProvider><ModelsProvider><BotsProvider><ChatProvider>
          <ChatScreen key={id} session={id} think={false} onThink={() => {}} onOpened={onOpened} onEditBot={() => {}} />
        </ChatProvider></BotsProvider></ModelsProvider></SettingsProvider>
      </ConfirmProvider>
    </ToastProvider>
  );
  const { rerender } = render(page(session));
  return { onOpened, open: (id: string) => rerender(page(id)) };
};
const field = () => screen.getByRole('textbox');
const type = (text: string) => {
  field().textContent = text;
  fireEvent.input(field());
};

test('a lost piece loads the conversation again and the answer goes on', async () => {
  show('s');
  await screen.findByRole('button', { name: 'Dừng trả lời' });
  send('chat.delta', delta(1, 'Xin '));
  const loads = vi.mocked(ChatService.GetMessages).mock.calls.length;
  send('chat.delta', delta(3, 'bạn'));
  expect(ChatService.GetMessages).toHaveBeenCalledTimes(loads + 1);
  send('chat.delta', delta(4, ' nhé'));
  await waitFor(() => expect(screen.getByText(/Xin … bạn nhé/)).toBeTruthy());

  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Done, 'Xin chào bạn nhé')]));
  send('chat.changed', { session: 's', seq: 2, state: 'done', code: '', kept: false });
  expect(await screen.findByText('Xin chào bạn nhé')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Dừng trả lời' })).toBeNull();
});

test('a piece that comes before the sent message is answered is kept', async () => {
  let started = (_: never) => {};
  vi.mocked(ChatService.SendMessage).mockReturnValue(new Promise((resolve) => (started = resolve)) as never);
  const { onOpened, open } = show(null);
  type('Chào');
  fireEvent.keyDown(field(), { key: 'Enter' });
  send('chat.delta', delta(1, 'Xin chào'));
  started(await answer({ session: 's', seq: 2 }));
  await waitFor(() => expect(onOpened).toHaveBeenCalledWith('s'));
  open('s');
  expect(await screen.findByText('Xin chào')).toBeTruthy();
});

test('an older list of messages does not throw away the pieces of the next answer', async () => {
  const store = new ChatStore();
  let loaded = (_: never) => {};
  vi.mocked(ChatService.GetMessages).mockReturnValue(new Promise((resolve) => (loaded = resolve)) as never);
  const load = store.load('s');
  store.onDelta({ session: 's', seq: 4, n: 1, text: 'Mới', thinking: '', calling: '' });
  loaded(await answer([asked, reply(State.Done, 'Cũ')]));
  await load;
  expect(store.state.live['s']?.text).toBe('Mới');
});

test('Enter while a letter is being composed does not send, and a refused message stays', async () => {
  vi.mocked(ChatService.SendMessage).mockImplementation(() => refusal('App đang viết.'));
  show(null);
  type('Tiếng Việt');
  fireEvent.keyDown(field(), { key: 'Enter', isComposing: true });
  fireEvent.keyDown(field(), { key: 'Enter', keyCode: 229 });
  fireEvent.keyDown(field(), { key: 'Enter', shiftKey: true });
  expect(ChatService.SendMessage).not.toHaveBeenCalled();
  fireEvent.keyDown(field(), { key: 'Enter' });
  expect((await screen.findByRole('alert')).textContent).toBe('App đang viết.');
  expect(field().textContent).toBe('Tiếng Việt');
});

test('the loading of a model and a reduced one are told', async () => {
  show('s');
  expect(await screen.findByText('Đang chuẩn bị trả lời')).toBeTruthy();
  const engine = { model: 'm', window: 4096, wanted: 8192, cpu_only: false, reduced: true, reason: 'memory' };
  send('engine.state', { ...engine, phase: 'starting' });
  expect(screen.getByText(/Đang nạp mô hình/)).toBeTruthy();
  expect(screen.queryByRole('note')).toBeNull();
  send('engine.state', { ...engine, phase: 'ready' });
  expect(screen.queryByText(/Đang nạp mô hình/)).toBeNull();
  expect(screen.getByRole('note').textContent).toBe('Nhớ ít hơn');
});

test('HTML, links and pictures in an answer stay harmless text', () => {
  const text = '<img src=x onerror="alert(1)">\n\n<script>alert(1)</script>\n\na <b onclick="x()">b</b> [bấm](javascript:alert(1)) ![hình](https://a.vn/x.png) https://b.vn\n\n| <iframe src=y> |\n|-|\n| [c](data:text/html,x) |';
  const { container } = render(<ToastProvider><Markdown text={text} /></ToastProvider>);
  expect(container.querySelector('a, img, script, iframe, b, [onclick], [onerror], [src], [href]')).toBeNull();
  expect(container.textContent).toContain('<script>alert(1)</script>');
  expect(container.textContent).toContain('bấm (javascript:alert(1))');
});

test('an answer nested too deeply to parse is still shown', () => {
  const text = `${'> '.repeat(5000)}x`;
  const { container } = render(<ToastProvider><Markdown text={text} /></ToastProvider>);
  expect(container.textContent).toContain('x');
});

/** Tries again while the earlier answer is there, and lets the attempt end. */
const tryAgain = async (state: string, code: string) => {
  const earlier = () => answer([asked, reply(State.Done, 'Câu cũ')]);
  vi.mocked(ChatService.GetMessages).mockImplementation(earlier);
  vi.mocked(ChatService.RetryAnswer).mockImplementation(() => answer({ session: 's', seq: 2 }));
  show('s');
  await screen.findByText('Câu cũ');
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Writing)]));
  fireEvent.click(screen.getByRole('button', { name: 'Trả lời lại' }));
  await screen.findByRole('button', { name: 'Dừng trả lời' });
  send('chat.delta', { ...delta(1, ''), thinking: 'Nghĩ dở' });
  vi.mocked(ChatService.GetMessages).mockImplementation(earlier);
  send('chat.changed', { session: 's', seq: 2, state, code, kept: true });
  await screen.findByText('Câu cũ');
};

test('the earlier answer stays after a failed attempt, with the reason, until the next attempt', async () => {
  await tryAgain('failed', 'no_memory');
  const notice = screen.getByRole('status').textContent;
  expect(notice).toContain('câu trả lời trước vẫn được giữ');
  expect(notice).toContain('Máy không đủ bộ nhớ');
  expect(screen.queryByText('Đã suy nghĩ')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Trả lời lại' }));
  await waitFor(() => expect(screen.queryByText(/vẫn được giữ/)).toBeNull());
});

test('the earlier answer stays after a stopped attempt, and the notice can be closed', async () => {
  await tryAgain('stopped', '');
  expect(screen.getByRole('status').textContent).toBe('Đã dừng, câu trả lời trước vẫn được giữ');
  fireEvent.click(screen.getByRole('button', { name: 'Đóng' }));
  expect(screen.queryByRole('status')).toBeNull();
});

test('the thinking time of a kept attempt is not given to the earlier answer', async () => {
  const store = new ChatStore();
  store.onDelta({ ...delta(1, ''), thinking: 'Nghĩ' });
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Done, 'Câu cũ')]));
  store.onChanged({ session: 's', seq: 2, state: 'stopped', code: '', kept: true });
  await waitFor(() => expect(store.state.live['s']).toBeUndefined());
  expect(store.state.seconds).toEqual({});
});

test('an answer that is not on the disk says so, and a refused next question stays in the field', async () => {
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, new Message({ ...reply(State.Done, 'Chỉ trong bộ nhớ'), code: 'not_saved' })]));
  vi.mocked(ChatService.SendMessage).mockImplementation(() => refusal('Có lỗi ngoài dự kiến.'));
  show('s');
  expect(await screen.findByText('Chỉ trong bộ nhớ')).toBeTruthy();
  expect(screen.getByText('Câu trả lời này chưa lưu được')).toBeTruthy();
  expect(screen.getAllByRole('button', { name: 'Sao chép câu trả lời' })).toHaveLength(1);
  type('Tiếp nhé');
  fireEvent.keyDown(field(), { key: 'Enter' });
  await screen.findByRole('alert');
  expect(field().textContent).toBe('Tiếp nhé');
  expect(screen.getByText('Câu trả lời này chưa lưu được')).toBeTruthy();
});

test('an answer that was cut off can be written on', async () => {
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Cut, 'Phần một')]));
  vi.mocked(ChatService.ContinueAnswer).mockImplementation(() => answer({ session: 's', seq: 2 }));
  show('s');
  const goOn = await screen.findByRole('button', { name: 'Viết tiếp' });
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, reply(State.Writing)]));
  fireEvent.click(goOn);
  await screen.findByRole('button', { name: 'Dừng trả lời' });
  expect(ChatService.ContinueAnswer).toHaveBeenCalledWith('s');
  send('chat.delta', delta(1, 'Phần một và hai'));
  await waitFor(() => expect(screen.getByText(/Phần một và hai/)).toBeTruthy());
});
