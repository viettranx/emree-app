import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { SettingsService, WebAccess, WebService } from '../../api/localai/internal/api';
import { ConfirmProvider } from '../../components/confirm-dialog';
import { ToastProvider } from '../../components/toast';
import { SettingsProvider } from '../../lib/settings-context';
import { WebSection } from './web-section';

vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/webservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (message_vi: string) => Promise.resolve({ ok: false, data: false, error: { code: 'site_local', message_vi } }) as never;
const source = (id: string, more: object = {}) => ({ id, has_key: false, takes_key: id !== 'duckduckgo', needs_key: id === 'brave', ...more });
const access = (sources = ['duckduckgo', 'exa', 'tavily', 'brave'].map((id) => source(id))) =>
  vi.mocked(WebService.GetWebAccess).mockImplementation(() => answer(new WebAccess({ groups: [{ id: 'government', sites: [{ host: 'gov.vn', subdomains: true }] }, { id: 'mine', sites: [] }], blocked: [{ host: 'facebook.com', subdomains: true }], sources })));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'web.enabled': true, 'web.unknown_sites': 'ask', 'web.source': 'brave', 'web.page_size': 'auto' }));
  access();
});
const show = () => render(<ToastProvider><SettingsProvider><ConfirmProvider><WebSection /></ConfirmProvider></SettingsProvider></ToastProvider>);
const press = (name: string | RegExp, inside: Pick<typeof screen, 'getByRole'> = screen) => act(async () => void fireEvent.click(inside.getByRole('button', { name })));

test('a website that Go refuses stays in the dialog with the reason', async () => {
  vi.mocked(WebService.AllowSite).mockImplementationOnce(() => refusal('Đây là địa chỉ trong mạng nội bộ.')).mockImplementation(() => answer(true));
  show();
  fireEvent.click(await screen.findByRole('button', { name: 'Thêm trang' }));
  const dialog = within(screen.getByRole('dialog', { name: 'Thêm trang được phép' }));
  const field = dialog.getByRole<HTMLInputElement>('textbox', { name: 'Địa chỉ trang' });
  expect(document.activeElement).toBe(field);
  expect(dialog.getByRole<HTMLButtonElement>('button', { name: 'Thêm' }).disabled).toBe(true);
  fireEvent.change(field, { target: { value: ' 192.168.1.1 ' } });
  await press('Thêm', dialog);
  expect(dialog.getByRole('alert').textContent).toBe('Đây là địa chỉ trong mạng nội bộ.');
  fireEvent.change(field, { target: { value: 'nvidia.com' } });
  expect(dialog.queryByRole('alert')).toBeNull();
  fireEvent.click(dialog.getByRole('checkbox'));
  await act(async () => void fireEvent.submit(field));
  expect(vi.mocked(WebService.AllowSite).mock.calls).toEqual([['192.168.1.1', true], ['nvidia.com', false]]);
  expect(screen.queryByRole('dialog')).toBeNull();
});

test('taking a website off a list is confirmed first', async () => {
  vi.mocked(WebService.RemoveSite).mockImplementation(() => answer(true));
  show();
  fireEvent.click(await screen.findByRole('button', { name: 'Bỏ Mọi trang .gov.vn' }));
  expect(WebService.RemoveSite).not.toHaveBeenCalled();
  await press('Bỏ khỏi danh sách');
  expect(WebService.RemoveSite).toHaveBeenLastCalledWith('gov.vn');
  await press('Bỏ chặn facebook.com');
  await press('Bỏ chặn');
  expect(WebService.RemoveSite).toHaveBeenLastCalledWith('facebook.com');
});

test('the order of the search services is told as Go gives it, with Brave only when it has a key', async () => {
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'web.source': 'auto' }));
  const { unmount } = show();
  await screen.findByText('Trang được phép');
  await press('Nâng cao');
  expect(screen.getByText('App dùng DuckDuckGo trước. Khi DuckDuckGo bận thì chuyển sang Exa, rồi Tavily.')).toBeTruthy();
  await press(/^Nguồn tìm kiếm/);
  expect(screen.getAllByRole('menuitemradio').map((one) => one.textContent)).toEqual(['Tự chọn', 'DuckDuckGo', 'Exa', 'Tavily', 'Brave Search']);
  unmount();
  access([source('duckduckgo'), source('exa'), source('tavily'), source('brave', { has_key: true })]);
  show();
  await screen.findByText('Trang được phép');
  await press('Nâng cao');
  expect(screen.getByText(/sang Exa, rồi Tavily, rồi Brave Search\.$/)).toBeTruthy();
});

test('a key is sent once and never shown again', async () => {
  vi.mocked(WebService.SetKey).mockImplementation(() => answer(true));
  const { unmount } = show();
  await screen.findByText('Trang được phép');
  await press('Nâng cao');
  expect(screen.getByText(/chưa có khoá Brave Search/)).toBeTruthy();
  const field = screen.getByLabelText<HTMLInputElement>('Khoá Brave Search');
  expect(field.type).toBe('password');
  fireEvent.change(field, { target: { value: 'bí-mật' } });
  await press('Lưu khoá Brave Search');
  expect(WebService.SetKey).toHaveBeenCalledWith('brave', 'bí-mật');
  await waitFor(() => expect(field.value).toBe(''));
  unmount();
  access([source('brave', { has_key: true })]);
  show();
  await screen.findByText('Trang được phép');
  await press('Nâng cao');
  expect(screen.getByText('Đã có khoá')).toBeTruthy();
  expect(screen.queryByLabelText('Khoá Brave Search')).toBeNull();
});
