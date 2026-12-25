import { Events } from '@wailsio/runtime';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { Attachment, ChatService } from '../../api/localai/internal/api';
import { File } from '../../api/localai/internal/workflows/chat';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { SettingsProvider } from '../../lib/settings-context';
import { BotsProvider } from '../bots/bots-context';
import { ModelsProvider } from '../models/models-context';
import { ChatProvider } from './chat-context';
import { ChatScreen } from './chat-screen';
import { fromMessage, toMessage, withOldestGone, type Draft, type Pill } from './draft';
import { pillNode, readDraft, writeDraft } from './draft-dom';
import { FilePill } from './file-pill';

vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/botsservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (code: string, message_vi: string) => Promise.resolve({ ok: false, data: {}, error: { code, message_vi } }) as never;
const pill = (token: string, more: Partial<Pill> = {}): Pill => ({ token, name: `${token}.docx`, path: `/tệp/${token}.docx`, size: 9, order: 1, gone: false, ...more });
const mould = () => {
  const { container } = render(<FilePill file={new File()} inBox />);
  return container.firstElementChild as HTMLElement;
};
const box = (html = '') => Object.assign(document.createElement('div'), { innerHTML: html });

const field = () => screen.getByRole('textbox');
const enter = (more = {}) => fireEvent.keyDown(field(), { key: 'Enter', ...more });
const type = (text: string) => {
  field().append(text);
  fireEvent.input(field());
};
const page = (id: string | null) => (
  <ToastProvider>
    <ConfirmProvider>
      <SettingsProvider><ModelsProvider><BotsProvider><ChatProvider><ChatScreen key={id} session={id} think={false} onThink={() => {}} onOpened={() => {}} onEditBot={() => {}} /></ChatProvider></BotsProvider></ModelsProvider></SettingsProvider>
    </ConfirmProvider>
  </ToastProvider>
);
const pick = async (name: string) => {
  vi.mocked(ChatService.PickFile).mockImplementation(() => answer(new Attachment({ token: name, name, path: `/tệp/${name}`, size: 9 })));
  fireEvent.click(screen.getByRole('button', { name: /^Thêm tệp/ }));
  await within(field()).findByRole('button', { name: `Tệp ${name}` });
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(ChatService.GetMessages).mockImplementation(() => answer([]));
});

test('dropped files become pills, one that cannot be read is told, and those for another part are left', async () => {
  let drop = (_: { data: unknown }) => {};
  vi.spyOn(Events, 'On').mockImplementation((name, handle) => {
    if (name === 'file.dropped') drop = handle as typeof drop;
    return () => {};
  });
  vi.mocked(ChatService.TakeFile).mockImplementation((token) => (token === 'x' ? refusal('file_format', 'Không đọc được loại tệp này') : answer(new Attachment({ token, name: `${token}.docx`, path: `/tệp/${token}.docx`, size: 9 }))));
  render(page(null));
  await screen.findByRole('textbox');
  await act(async () => drop({ data: { part: 'report', files: [{ token: 'r', name: 'r.docx' }] } }));
  expect(ChatService.TakeFile).not.toHaveBeenCalled();
  await act(async () => drop({ data: { part: 'chat', files: ['a', 'x', 'b'].map((token) => ({ token, name: token })) } }));
  await within(field()).findByRole('button', { name: 'Tệp b.docx' });
  expect(field().querySelectorAll('[data-token]')).toHaveLength(2);
  await screen.findByText('Không đọc được loại tệp này');
  vi.mocked(Events.On).mockRestore();
});

test('a draft becomes text with marks and tokens, and a message becomes text and files again', () => {
  const draft: Draft = ['So sánh ', pill('a'), ' với ', pill('b'), ' nhé [[file:1]]\n'];
  expect(toMessage(draft)).toEqual({ text: 'So sánh [[file:1]] với [[file:2]] nhé [ [file:1]]', tokens: ['a', 'b'] });
  expect(toMessage([pill('a'), ' '])).toEqual({ text: '[[file:1]]', tokens: ['a'] });
  const [a, b] = [new File({ name: 'a.md' }), new File({ name: 'b.md' })];
  expect(fromMessage('Đọc [[file:1]] rồi [[file:3]]', [a, b])).toEqual(['Đọc ', a, ' rồi ', '[[file:3]]', b]);
  expect(fromMessage('[[file:1]] và [[file:0]]', [])).toEqual(['[[file:1]]', ' và ', '[[file:0]]']);
});

test('the content of the box is read as text and pills, and written back the same', () => {
  const drafts: Draft[] = [[], ['Một\nhai\n'], [pill('a', { name: '<img src=x onerror=1>.docx', gone: true }), ' và ', pill('b')], ['<b>đậm</b> & ', pill('a')]];
  for (const draft of drafts) {
    const target = box();
    writeDraft(target, mould(), draft);
    expect(target.querySelector('img, b')).toBeNull();
    expect(readDraft(target)).toEqual(draft);
  }
  expect(readDraft(box('a<div>b</div><div><br></div><div>c&nbsp;d</div>'))).toEqual(['a\nb\n\nc d']);
  expect(readDraft(box('a<br>b<br>'))).toEqual(['a\nb']);
  expect(readDraft(box('<br>'))).toEqual([]);
  expect(pillNode(mould(), pill('a')).textContent).toBe('a.docx');
});

test('only the file that was chosen first is marked as gone', () => {
  const draft: Draft = [pill('mới', { order: 5 }), pill('cũ', { order: 2 }), pill('cũ nhất', { order: 1, gone: true })];
  expect(withOldestGone(draft).map((part) => typeof part !== 'string' && part.gone)).toEqual([false, true, true]);
});

test('a draft keeps its files while another conversation is open', async () => {
  const { rerender } = render(page('một'));
  type('Tóm tắt ');
  await pick('hợp đồng.docx');
  rerender(page('hai'));
  expect(field().textContent).toBe('');
  rerender(page('một'));
  expect(field().textContent).toContain('Tóm tắt hợp đồng.docx');
  vi.mocked(ChatService.SendMessage).mockImplementation(() => answer({ session: 'một', seq: 2 }));
  enter();
  await waitFor(() => expect(ChatService.SendMessage).toHaveBeenCalledWith('một', 'assistant', 'Tóm tắt [[file:1]]', false, false, ['hợp đồng.docx']));
  await waitFor(() => expect(field().textContent).toBe(''));
});

test('a file that is ready after the person left goes into the draft it was chosen for', async () => {
  let ready = (_: never) => {};
  vi.mocked(ChatService.PickFile).mockReturnValue(new Promise((resolve) => (ready = resolve)) as never);
  const { rerender } = render(page('một'));
  type('Đọc ');
  fireEvent.click(screen.getByRole('button', { name: /^Thêm tệp/ }));
  expect(screen.getByText('Đang mở tệp')).toBeTruthy();
  rerender(page('hai'));
  await act(async () => ready(await answer(new Attachment({ token: 't', name: 'a.md', path: '/a.md', size: 1 }))));
  expect(field().textContent).toBe('');
  rerender(page('một'));
  expect(field().textContent).toContain('Đọc a.md');
});

test('a refused message keeps its files; one that Go has forgotten is marked and can be chosen again', async () => {
  render(page('s'));
  await pick('cũ.docx');
  await pick('mới.docx');
  vi.mocked(ChatService.SendMessage).mockImplementation(() => refusal('file_gone', 'Bạn hãy chọn lại tệp giúp nhé.'));
  enter();
  const gone = await within(field()).findByRole('button', { name: 'Tệp cũ.docx, cần chọn lại' });
  expect(screen.getByRole('alert').textContent).toContain('chọn lại tệp');
  expect(within(field()).getByRole('button', { name: 'Tệp mới.docx' })).toBeTruthy();
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Gửi (Enter)' }).disabled).toBe(true);
  vi.mocked(ChatService.PickFile).mockImplementation(() => answer(new Attachment({ token: 'c', name: 'thay.docx', path: '/thay.docx', size: 1 })));
  fireEvent.click(gone);
  fireEvent.click(await screen.findByRole('menuitem', { name: 'Chọn lại tệp' }));
  await within(field()).findByRole('button', { name: 'Tệp thay.docx' });
  expect(within(field()).queryByRole('button', { name: /cần chọn lại/ })).toBeNull();
  expect(field().textContent?.indexOf('thay')).toBeLessThan(field().textContent?.indexOf('mới') ?? 0);
});

test('while a word is being composed Enter does not send and a file waits for the end of the word', async () => {
  let ready = (_: never) => {};
  vi.mocked(ChatService.PickFile).mockReturnValue(new Promise((resolve) => (ready = resolve)) as never);
  render(page('s'));
  fireEvent.click(screen.getByRole('button', { name: /^Thêm tệp/ }));
  fireEvent.compositionStart(field());
  type('Tieengs');
  enter();
  await act(async () => ready(await answer(new Attachment({ token: 't', name: 'a.md', path: '/a.md', size: 1 }))));
  expect(field().textContent).toBe('Tieengs');
  field().textContent = 'Tiếng';
  fireEvent.compositionEnd(field());
  enter({ keyCode: 229 });
  await within(field()).findByRole('button', { name: 'Tệp a.md' });
  expect(field().textContent).toContain('Tiếng');
  expect(ChatService.SendMessage).not.toHaveBeenCalled();
});

test('pasting brings only plain text', () => {
  render(page('s'));
  fireEvent.paste(field(), { clipboardData: { getData: (kind: string) => (kind === 'text/plain' ? 'một\r\n<b>hai</b>' : '<b>khác</b>') } });
  expect(field().textContent).toBe('một\n<b>hai</b>');
  expect(field().querySelector('b')).toBeNull();
});
