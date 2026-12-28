import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { Source } from '../../api/localai/internal/agent';
import { ChatService } from '../../api/localai/internal/api';
import { ToastProvider } from '../../components/toast';
import { answerName, answerPage, answerText, hasTable } from './answer-file';
import { SaveAnswer } from './save-answer';

vi.mock('../../api/localai/internal/api/chatservice');

const TABLE = '## **Kế hoạch** tất niên:\n\n| Ban | Việc |\n|:-|-:|\n| Hậu cần | Đặt chỗ<br>xe |';
const show = (text: string, sources: Source[] = []) => render(<ToastProvider><SaveAnswer text={text} sources={sources} /></ToastProvider>);
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(ChatService.SaveAnswer).mockImplementation(((name: string, kind: string) => Promise.resolve({ ok: true, data: `${name}.${kind}`, error: null })) as never);
});

test('an answer is saved as the chosen kind of file, named after its heading', async () => {
  show(TABLE);
  press('Tải câu trả lời về');
  expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toHaveLength(4);
  fireEvent.click(screen.getByRole('menuitem', { name: /Word/ }));
  await waitFor(() => expect(ChatService.SaveAnswer).toHaveBeenCalledWith('Kế hoạch tất niên', 'docx', expect.stringContaining('<td align="right">Đặt chỗ<br>xe</td>')));
  expect(await screen.findByText('Đã lưu Kế hoạch tất niên.docx')).toBeTruthy();
});

test('Markdown is saved as it was written, and a table file needs a table', async () => {
  show('Xin **chào**');
  press('Tải câu trả lời về');
  expect(screen.queryByRole('menuitem', { name: /csv/ })).toBeNull();
  fireEvent.click(screen.getByRole('menuitem', { name: /Markdown/ }));
  await waitFor(() => expect(ChatService.SaveAnswer).toHaveBeenCalledWith('Xin chào', 'md', 'Xin **chào**\n'));
});

test('what a model writes stays text in the file', () => {
  const page = answerPage('<script>alert(1)</script>\n\na <b onclick="x()">b</b> [bấm](https://a.vn/?a=1&b="2") ![hình](https://a.vn/x.png) `<i>` &lt;u&gt;\n\n- một\n  1. hai\n- [x] ba');
  const box = document.createElement('div');
  box.innerHTML = page;
  expect(box.querySelector('script, img, a, [onclick], u')).toBeNull();
  expect(box.textContent).toContain('<script>alert(1)</script>');
  expect(box.querySelector('ul > li > ol > li')?.textContent).toBe('hai');
  expect(box.textContent).toContain('☑ ba');
});

test('the pages an answer refers to stand below it in a file', () => {
  const text = answerText('Giá 5 đ [1].', [new Source({ n: 1, title: 'Bảng\ngiá', host: 'a.vn', url: 'https://a.vn/gia' })]);
  expect(text).toBe('Giá 5 đ [1].\n\n## Nguồn\n\n- [1] Bảng giá: https://a.vn/gia');
  expect(answerPage(text)).toContain('<li>[1] Bảng giá: https://a.vn/gia</li>');
});

test('names and tables', () => {
  expect(answerName('---')).toBe('Câu trả lời');
  expect(answerName(`${'rất dài '.repeat(20)}`).length).toBeLessThanOrEqual(60);
  expect(hasTable('a | b')).toBe(false);
  expect(hasTable('- một\n\n  | a |\n  |---|\n  | b |')).toBe(true);
});
