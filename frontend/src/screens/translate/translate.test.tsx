import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Events } from '@wailsio/runtime';
import { beforeEach, expect, test, vi } from 'vitest';
import { ChatService, TranslateService } from '../../api/localai/internal/api';
import { Item, TextResult } from '../../api/localai/internal/workflows/translate';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { ChatProvider } from '../chat/chat-context';
import { DocumentStore } from './document-store';
import { withSource, withTarget } from './languages';
import { tellNotes } from './problem-text';
import { TextStore } from './text-store';
import { TranslateProvider, type Tab } from './translate-context';
import { TranslateScreen } from './translate-screen';

vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/translateservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const languages = { source: '', target: 'vi' };
const piece = (paragraph: number, text: string, reset = false) => ({ id: 't', paragraph, text, reset });
const item = (id: string, state: string, more: Partial<Item> = {}) => new Item({ id, name: `${id}.docx`, state, target: 'vi', size: 1000, ...more });

let handlers: Record<string, (event: { data: unknown }) => void>;
const send = (name: string, data: unknown) => act(() => handlers[name]?.({ data }));

const show = (tab: Tab) =>
  render(
    <ToastProvider><ConfirmProvider><ChatProvider><TranslateProvider><TranslateScreen tab={tab} onTab={() => {}} /></TranslateProvider></ChatProvider></ConfirmProvider></ToastProvider>,
  );

beforeEach(() => {
  vi.clearAllMocks();
  handlers = {};
  vi.spyOn(Events, 'On').mockImplementation(((name: string, handle: (event: { data: unknown }) => void) => ((handlers[name] = handle), () => {})) as never);
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListTerms).mockImplementation(() => answer([]));
});

test('pieces and even the end may come before StartText has answered', async () => {
  let started = (_: never) => {};
  vi.mocked(TranslateService.StartText).mockReturnValue(new Promise((resolve) => (started = resolve)) as never);
  vi.mocked(TranslateService.GetText).mockImplementation(() => answer(new TextResult({ text: 'Xin chào', source: 'en' })));
  const store = new TextStore();
  const start = store.start('Hello', languages);
  store.onPiece({ ...piece(0, 'của đoạn cũ'), id: 'old' });
  store.onPiece(piece(0, 'Xin '));
  store.onPiece(piece(0, 'chào'));
  store.onDone({ id: 't' });
  const seen: unknown[] = [];
  store.subscribe(() => seen.push(store.state.text));
  started(await answer('t'));
  await start;
  expect(seen[0]).toEqual({ status: 'running', id: 't', parts: { 0: 'Xin chào' } });
  expect(store.state.text).toMatchObject({ status: 'done', result: { text: 'Xin chào' } });
});

test('reset empties only its own paragraph', async () => {
  vi.mocked(TranslateService.StartText).mockImplementation(() => answer('t'));
  const store = new TextStore();
  await store.start('Hello', languages);
  store.onPiece(piece(0, 'Một'));
  store.onPiece(piece(1, '', true));
  store.onPiece(piece(1, 'Sai'));
  store.onPiece(piece(1, '', true));
  store.onPiece(piece(1, 'Hai'));
  store.onPiece(piece(1, ' nhé'));
  // The refused answer stays until the next one is complete; the paragraph is never emptied.
  expect(store.state.text).toMatchObject({ parts: { 0: 'Một', 1: 'Sai' } });
  store.onPiece(piece(2, 'Ba', true));
  expect(store.state.text).toMatchObject({ parts: { 0: 'Một', 1: 'Hai nhé', 2: 'Ba' } });
  // A long paragraph goes on with its next part.
  store.onPiece(piece(2, 'Ba bốn ', true));
  store.onPiece(piece(2, 'năm'));
  expect(store.state.text).toMatchObject({ parts: { 2: 'Ba bốn năm' } });
});

test('a text can be copied only after the checked translation is in', async () => {
  vi.mocked(TranslateService.StartText).mockImplementation(() => answer('t'));
  let checked = (_: never) => {};
  vi.mocked(TranslateService.GetText).mockReturnValue(new Promise((resolve) => (checked = resolve)) as never);
  show('text');
  fireEvent.change(await screen.findByRole('textbox'), { target: { value: 'Hello' } });
  fireEvent.click(screen.getByRole('button', { name: 'Dịch' }));
  await waitFor(() => expect(TranslateService.StartText).toHaveBeenCalledWith('Hello', languages));
  send('translate.text', piece(0, 'Chào chưa kiểm tra'));
  expect(screen.getByText('Chào chưa kiểm tra')).toBeTruthy();
  send('translate.text_done', { id: 't' });
  expect(screen.queryByRole('button', { name: 'Sao chép bản dịch' })).toBeNull();
  checked(await answer(new TextResult({ text: 'Chào', source: 'en' })));
  expect(await screen.findByRole('button', { name: 'Sao chép bản dịch' })).toBeTruthy();
  expect(screen.getByText('Chào')).toBeTruthy();
});

test('progress changes only the row of its own document', async () => {
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([item('một', 'running'), item('hai', 'queued')]));
  show('document');
  const row = async (name: string) => (await screen.findByText(`${name}.docx`)).closest('li')!;
  const other = (await row('hai')).innerHTML;
  send('translate.progress', { run: 'một', done: 14, total: 32, fraction: 0.44, problems: 1 });
  expect(within(await row('một')).getByText('44%')).toBeTruthy();
  expect(within(await row('một')).getByText('Đoạn 14/32 · 1 đoạn cần xem lại')).toBeTruthy();
  expect((await row('hai')).innerHTML).toBe(other);
});

test('the time left is told only after enough was measured, without what was known before', async () => {
  vi.useFakeTimers();
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([item('a', 'running', { progress: 0.4 })]));
  const store = new DocumentStore();
  await store.load();
  const at = (fraction: number, seconds: number) => {
    vi.advanceTimersByTime(seconds * 1000);
    store.onProgress({ run: 'a', done: 1, total: 9, fraction, problems: 0 });
    return store.state.live['a']?.left;
  };
  expect(at(0.4, 0)).toBeNull(); // known from before the pause
  expect(at(0.5, 5)).toBeNull();
  expect(at(0.55, 5)).toBeNull();
  expect(at(0.6, 20)).toBeCloseTo(100);
  vi.useRealTimers();
});

test('both sides never hold the same language', () => {
  expect(withSource(languages, 'vi')).toEqual({ source: 'vi', target: 'en' });
  expect(withSource({ source: 'en', target: 'vi' }, 'vi')).toEqual({ source: 'vi', target: 'en' });
  expect(withTarget({ source: 'en', target: 'vi' }, 'en')).toEqual({ source: 'vi', target: 'en' });
  expect(withTarget(languages, 'ko')).toEqual({ source: '', target: 'ko' });
});

test('a note of a kind the page does not know is still told', () => {
  const [known, unknown] = tellNotes([{ code: 'deletions_moved', value: '2' }, { code: 'new_kind' }]);
  expect(known).toContain('2 đoạn');
  expect(unknown).toContain('so lại với bản gốc');
});
