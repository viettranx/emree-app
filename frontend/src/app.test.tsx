import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { AppInfo, ChatService, Failure, ModelsService, SettingsService, SystemService, TranslateService } from './api/localai/internal/api';
import { View } from './api/localai/internal/models';
import { App } from './app';

vi.mock('./api/localai/internal/api/systemservice');
vi.mock('./api/localai/internal/api/chatservice');
vi.mock('./api/localai/internal/api/botsservice');
vi.mock('./api/localai/internal/api/modelsservice');
vi.mock('./api/localai/internal/api/settingsservice');
vi.mock('./api/localai/internal/api/translateservice');

// The bindings return a cancellable promise; the app only awaits it.
const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = (message: string) => Promise.resolve({ ok: false, error: new Failure({ code: 'x', message_vi: message }) }) as never;
const info = (problem: Failure | null = null) => answer(new AppInfo({ name: 'App thử', version: '1', os: 'windows', problem }));

beforeEach(() => {
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View()));
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => info());
  vi.mocked(SystemService.GetStartAtLogin).mockImplementation(() => answer(false));
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': true, 'ui.theme': 'light', 'network.offline_mode': false }));
});

test('a refused setting goes back and says why', async () => {
  let refuse = (_: never) => {};
  vi.mocked(SettingsService.Set).mockReturnValue(new Promise((resolve) => (refuse = resolve)) as never);
  render(<App />);
  fireEvent.click(await screen.findByRole('button', { name: 'Cài đặt' }));
  const dark = await screen.findByRole('radio', { name: 'Tối' });
  fireEvent.click(dark);
  expect(dark.getAttribute('aria-checked')).toBe('true');
  expect(document.documentElement.classList.contains('dark')).toBe(true);

  refuse(await refusal('Giá trị này không dùng được.'));
  expect((await screen.findByRole('alert')).textContent).toBe('Giá trị này không dùng được.');
  await waitFor(() => expect(dark.getAttribute('aria-checked')).toBe('false'));
  expect(document.documentElement.classList.contains('dark')).toBe(false);
});

test('a problem with the data takes the whole window', async () => {
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => info(new Failure({ code: 'data_missing', message_vi: 'Hãy cắm lại ổ.' })));
  render(<App />);
  expect(await screen.findByText('Hãy cắm lại ổ.')).toBeTruthy();
  expect(screen.queryByRole('navigation')).toBeNull();
  expect(SettingsService.GetAll).not.toHaveBeenCalled();
});
