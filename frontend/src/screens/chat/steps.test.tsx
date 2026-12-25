import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { Step, StepState } from '../../api/localai/internal/agent';
import { ChatService, FilesService, Folder } from '../../api/localai/internal/api';
import { Mode, State as FolderState } from '../../api/localai/internal/files';
import { Message, Session, State } from '../../api/localai/internal/workflows/chat';
import { ToastProvider } from '../../components/toast';
import { SettingsProvider } from '../../lib/settings-context';
import { BotsProvider } from '../bots/bots-context';
import { ModelsProvider } from '../models/models-context';
import { ChatProvider } from './chat-context';
import { ChatScreen } from './chat-screen';
import { addPiece, addStep, mergeSteps } from './live-answer';
import { splitPath } from './step-text';

vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/filesservice');
vi.mock('../../api/localai/internal/api/botsservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const at = '2026-12-22T09:14:00+07:00';
const step = (n: number, state: StepState, more: Partial<Step> = {}) => new Step({ n, state, tool: 'read_file', path: `Hợp đồng/${n}.docx`, ...more });
const asked = new Message({ seq: 1, role: 'user', state: State.Done, text: 'Sửa giúp', created_at: at });
const reply = (state: State, steps: Step[], text = '') => new Message({ seq: 2, role: 'assistant', state, steps, text, seen_from: 1, created_at: at });
const piece = (n: number, more: object) => ({ session: 's', seq: 2, n, text: '', thinking: '', calling: '', ...more });

let send: (name: string, data: unknown) => void;
const load = (message: Message) => vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([asked, message]));

beforeEach(() => {
  vi.clearAllMocks();
  const handlers = new Map<string, (event: { data: unknown }) => void>();
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: never) => (handlers.set(name, handle), () => {})) as never);
  send = (name, data) => act(() => handlers.get(name)?.({ data }));
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([new Session({ id: 's', title: 'Sửa', updated_at: at })]));
  vi.mocked(FilesService.CheckGrants).mockImplementation(() => answer([new Folder({ id: '1', name: 'Hợp đồng', mode: Mode.ReadWrite, state: FolderState.OK })]));
});

const show = () => render(
  <ToastProvider><SettingsProvider><ModelsProvider><BotsProvider><ChatProvider>
    <ChatScreen session="s" think={false} onThink={() => {}} onOpened={() => {}} onEditBot={() => {}} />
  </ChatProvider></BotsProvider></ModelsProvider></SettingsProvider></ToastProvider>,
);

test('an event about a step counts more than what was loaded, and the order stays', () => {
  const loaded = [step(1, StepState.Done), step(2, StepState.Running)];
  const told = [step(3, StepState.Waiting), step(2, StepState.Done)];
  expect(mergeSteps(loaded, told).map(({ n, state }) => [n, state])).toEqual([[1, 'done'], [2, 'done'], [3, 'waiting']]);
  expect(mergeSteps(loaded)).toBe(loaded);
});

test('a new step takes over the live text, the same step does not', () => {
  const { live } = addPiece(undefined, piece(1, { text: 'Để mình đọc', thinking: 'Cần đọc' }));
  const calling = addPiece(live, piece(2, { calling: 'edit_file' })).live;
  expect(calling).toMatchObject({ text: 'Để mình đọc', calling: 'edit_file' });
  const begun = addStep(calling, 2, step(1, StepState.Waiting));
  expect(begun).toMatchObject({ n: 2, text: '', thinking: '', thinkingSince: null, seconds: null, calling: '' });
  const after = addPiece(begun, piece(3, { text: 'Xong' }));
  expect(after.gap).toBe(false);
  expect(addStep(after.live, 2, step(1, StepState.Done))).toMatchObject({ text: 'Xong', steps: [{ n: 1, state: 'done' }] });
  // A step can come before any piece; the first piece does not throw it away.
  expect(addPiece(addStep(undefined, 2, step(1, StepState.Done)), piece(1, { text: 'A' })).live.steps).toHaveLength(1);
  // A new attempt begins with nothing.
  expect(addPiece(after.live, piece(1, { text: 'B' })).live.steps).toHaveLength(0);
});

test('names from files cannot turn the direction of writing', () => {
  expect(splitPath('Hợp đồng/2026/a\u202excod.exe')).toEqual({ name: 'a\ufffdxcod.exe', place: 'Hợp đồng › 2026' });
});

test('yes and no go to the right step, once, and the focus leaves the card only after a press', async () => {
  load(reply(State.Writing, [step(1, StepState.Done)]));
  let said = (_: never) => {};
  vi.mocked(ChatService.AnswerStep).mockImplementation(() => new Promise((resolve) => (said = resolve)) as never);
  show();
  const field = await screen.findByRole('textbox');
  field.focus();
  await screen.findByText('Đã đọc tệp');
  send('chat.step', { session: 's', seq: 2, step: step(2, StepState.Waiting, { tool: 'edit_file', from: 3, to: 3, before: '<b>14:00</b>', after: '15:30' }) });
  expect(screen.getByRole('region', { name: 'Sửa tệp này nhé?' })).toBeTruthy();
  expect(screen.getByText('<b>14:00</b>')).toBeTruthy();
  expect(document.activeElement).toBe(field);

  const yes = screen.getByRole('button', { name: 'Đồng ý' });
  fireEvent.click(yes);
  fireEvent.click(yes);
  expect(vi.mocked(ChatService.AnswerStep).mock.calls).toEqual([['s', 2, 2, 'once']]);
  await act(async () => said(await answer(true)));
  send('chat.step', { session: 's', seq: 2, step: step(2, StepState.Done, { tool: 'edit_file' }) });
  expect(screen.queryByRole('button', { name: 'Đồng ý' })).toBeNull();
  vi.mocked(ChatService.OpenPath).mockImplementation(() => answer(true));
  fireEvent.click(screen.getByRole('button', { name: 'Mở tệp' }));
  expect(ChatService.OpenPath).toHaveBeenCalledWith('Hợp đồng/2.docx');

  send('chat.step', { session: 's', seq: 2, step: step(3, StepState.Waiting, { tool: 'create_file', after: 'Chào' }) });
  vi.mocked(ChatService.AnswerStep).mockImplementation(() => answer(false));
  fireEvent.click(screen.getByRole('button', { name: 'Không' }));
  expect(vi.mocked(ChatService.AnswerStep).mock.lastCall).toEqual(['s', 2, 3, 'no']);
  expect((await screen.findByRole('alert')).textContent).toBe('Bước này không còn chờ bạn nữa.');
});

test('many steps of a finished answer are folded, but not the words and the changed files', async () => {
  const steps = [1, 2, 3].map((n) => step(n, StepState.Done));
  load(reply(State.Done, [...steps, step(4, StepState.Done, { tool: 'create_file', after: 'A', text: 'Ba ý chính' }), step(5, StepState.Waiting, { tool: 'edit_file' })], 'Xong rồi'));
  show();
  expect(await screen.findByText('Đã làm 4 bước')).toBeTruthy();
  const outside = (text: string) => !screen.getByText(text).closest('details:not([open]) > :not(summary)');
  expect(['Ba ý chính', 'Đã tạo tệp', 'Xong rồi'].map(outside)).toEqual([true, true, true]);
  expect(outside('Đã dừng khi đang sửa tệp')).toBe(false); // nothing waits in an answer that has ended
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Đồng ý' })).toBeNull());
});
