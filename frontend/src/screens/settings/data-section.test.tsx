import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { AppInfo, ChatService, DataSizes, DeleteReport, Failure, ModelsService, PrivacyService, SettingsService, SystemService, TranslateService } from '../../api/localai/internal/api';
import { View } from '../../api/localai/internal/models';
import { App } from '../../app';

vi.mock('../../api/localai/internal/api/systemservice');
vi.mock('../../api/localai/internal/api/chatservice');
vi.mock('../../api/localai/internal/api/settingsservice');
vi.mock('../../api/localai/internal/api/privacyservice');
vi.mock('../../api/localai/internal/api/modelsservice');
vi.mock('../../api/localai/internal/api/translateservice');

// The bindings return a cancellable promise; the app only awaits it.
const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (code: string, message_vi: string) => Promise.resolve({ ok: false, error: new Failure({ code, message_vi }) }) as never;

const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name });

beforeEach(async () => {
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View()));
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => answer(new AppInfo({ name: 'App thử', os: 'windows' })));
  vi.mocked(SystemService.GetStartAtLogin).mockImplementation(() => answer(false));
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': true }));
  vi.mocked(PrivacyService.GetDataSizes).mockImplementation(() => answer(new DataSizes({ database: 5000, total: 5000, place: 'Ổ chính' })));
  render(<App />);
  fireEvent.click(await screen.findByRole('button', { name: 'Cài đặt' }));
  fireEvent.click(button('Dữ liệu và dung lượng'));
  await screen.findByText('Ổ chính');
});

test('a refused deletion says why and leaves the page usable', async () => {
  vi.mocked(PrivacyService.DeleteAllData).mockImplementation(() => refusal('folder_shared', 'Thư mục này trùng với một thư mục khác.'));
  fireEvent.click(button('Xoá toàn bộ dữ liệu'));
  fireEvent.click(screen.getByRole('checkbox'));
  fireEvent.click(button('Xoá tất cả'));
  expect((await screen.findByRole('alert')).textContent).toBe('Thư mục này trùng với một thư mục khác.');
  expect(screen.queryByText('Đang xoá dữ liệu')).toBeNull();
  expect(button('Xoá toàn bộ dữ liệu').closest('.hidden')).toBeNull();
});

test('deleting waits for the tick, then lists what remained', async () => {
  const report = new DeleteReport({ quitting: false, start_at_login: true, failed: ['app.db'], kept: ['ghi chú.txt'] });
  vi.mocked(PrivacyService.DeleteAllData).mockImplementation(() => answer(report));
  fireEvent.click(button('Xoá toàn bộ dữ liệu'));
  expect(button('Xoá tất cả').disabled).toBe(true);
  fireEvent.click(button('Xoá tất cả'));
  expect(screen.getByRole('alertdialog')).toBeTruthy();

  fireEvent.click(screen.getByRole('checkbox'));
  fireEvent.click(button('Xoá tất cả'));
  expect(await screen.findByText('app.db')).toBeTruthy();
  expect(screen.getByText('ghi chú.txt')).toBeTruthy();
  expect(screen.getByText(/Chưa tắt được “Tự mở app khi bật máy”/)).toBeTruthy();
  expect(button('Đóng app')).toBeTruthy();
});
