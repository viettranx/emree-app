import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { AppInfo, ChatService, Failure, ModelsService, SettingsService, SystemService, TranslateService } from '../api/localai/internal/api';
import { View } from '../api/localai/internal/models';
import { App } from '../app';
import en from '../i18n/en.json';
import reportsEn from '../i18n/report-pictures.en.json';
import reportsVi from '../i18n/report-pictures.vi.json';
import texts from '../i18n/vi.json';
import workflowsEn from '../i18n/workflow-pictures.en.json';
import workflowsVi from '../i18n/workflow-pictures.vi.json';
import { readDay } from '../components/date-field';
import { formatBytes, formatDay, formatDuration, formatMoment, formatTime } from './format';
import { language, setLanguage, startLanguage } from './language';
import { readNumber, tellNumber } from './read-number';
import { t } from './translate';

vi.mock('../api/localai/internal/api/systemservice');
vi.mock('../api/localai/internal/api/chatservice');
vi.mock('../api/localai/internal/api/botsservice');
vi.mock('../api/localai/internal/api/modelsservice');
vi.mock('../api/localai/internal/api/settingsservice');
vi.mock('../api/localai/internal/api/translateservice');

const answer = (data: unknown) => Promise.resolve({ ok: true, data, error: null }) as never;
const refusal = () => Promise.resolve({ ok: false, data: null, error: new Failure({ code: 'not_ready', message_vi: 'Chưa mở được.' }) }) as never;
const reload = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  sessionStorage.clear();
  // jsdom cannot load a page again.
  vi.stubGlobal('location', { ...window.location, reload });
});
afterEach(() => {
  vi.unstubAllGlobals();
  setLanguage('vi');
});

const LETTERS = /[ăâđêôơưàáảãạằắẳẵặầấẩẫậèéẻẽẹềếểễệìíỉĩịòóỏõọồốổỗộờớởỡợùúủũụừứửữựỳýỷỹỵ]/i;
/** Names of places and things that are the same in English. */
const NAMES = /Gò Vấp|Café|São Paulo/g;
const parts = (text: string) => [...new Set([...text.matchAll(/\{(\w+)/g)].map(([, name]) => name))].sort();

test('both languages have the same texts with the same parts', () => {
  expect(Object.keys(en)).toEqual(Object.keys(texts));
  for (const key of Object.keys(texts) as (keyof typeof texts)[]) expect([key, ...parts(en[key])]).toEqual([key, ...parts(texts[key])]);
  expect(Object.values(en).filter((text) => !text.trim() || LETTERS.test(text.replace(NAMES, '')))).toEqual([]);
});

test('the examples in the small pictures have the same shape in both languages', () => {
  const shape = (value: unknown): unknown => (Array.isArray(value) ? value.map(shape) : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).map(([key, one]) => [key, shape(one)])) : typeof value);
  expect(shape(reportsEn)).toEqual(shape(reportsVi));
  expect(shape(workflowsEn)).toEqual(shape(workflowsVi));
});

test('the word after a number fits the number', () => {
  setLanguage('en');
  expect(t('flow.save_all', { n: '1' })).toBe('Save all 1 file');
  expect(t('flow.save_all', { n: '3' })).toBe('Save all 3 files');
  expect(t('report.rows', { n: '1,234' })).toBe('1,234 rows');
  expect(t('time.hours', { h: '1', m: '5' })).toBe('1 hour 5 minutes');
  expect(t('flow.items', { done: '1' })).toBe('1/{all} {all|item|items}');
});

test('numbers are written and read in the way of the language', () => {
  expect(tellNumber(1234567.5)).toBe('1.234.567,5');
  expect(['1.500', '1,5', '1.5'].map(readNumber)).toEqual([1500, 1.5, 1.5]);
});

test('numbers, sizes and days in English', async () => {
  vi.resetModules();
  // The formats are made once, after the language is known.
  const now = await import('./language');
  now.setLanguage('en');
  const { readNumber: read, tellNumber: tell } = await import('./read-number');
  expect(tell(1234567.5)).toBe('1,234,567.5');
  expect(['1,500', '1.5', '1,234,567.25', '-1,500', '1,5', '1,50,0', 'x'].map(read)).toEqual([1500, 1.5, 1234567.25, -1500, 1.5, undefined, undefined]);
  const format = await import('./format');
  expect(format.formatBytes(1_550_000_000)).toBe('1.6\u00a0GB');
  expect(format.formatDay('2026-12-24')).toBe('24 Dec 2026');
  expect(format.formatDay('2026-05-04', false)).toBe('4 May');
  const at = new Date(2026, 11, 24, 9, 14);
  expect(format.formatMoment(at.toISOString(), at)).toBe('24 Dec, 09:14');
  expect(format.formatMoment(at.toISOString(), new Date(2027, 1, 1))).toBe('24 Dec 2026, 09:14');
  expect(format.formatTime(at.toISOString(), at)).toBe('09:14');
  expect(format.formatTime(at.toISOString(), new Date(2026, 11, 25))).toBe('24 Dec, 09:14');
  expect(format.formatDuration(3660)).toBe('1 hour 1 minute');
  const { inSentence, tellDays } = await import('../screens/reports/report-text');
  expect(tellDays('2026-12-01', '2026-12-24')).toBe('1 Dec – 24 Dec 2026');
  expect(['Order date', 'SKU', 'Q4 2026', 'Dec 2026', 'Month'].map(inSentence)).toEqual(['order date', 'SKU', 'Q4 2026', 'Dec 2026', 'month']);
});

test('Vietnamese days and sizes stay as they were', () => {
  const at = new Date(2026, 11, 4, 9, 14);
  expect(formatDay('2026-12-04')).toBe('04/12/2026');
  expect(formatMoment(at.toISOString(), at)).toBe('04/12, 09:14');
  expect(formatTime(at.toISOString(), at)).toBe('09:14');
  expect(formatDuration(3660)).toBe('1 giờ 1 phút');
  expect(formatBytes(1_550_000_000)).toBe('1,6\u00a0GB');
});

test('a typed day may name its month', () => {
  expect(['5/1/2027', '5 Jan 2027', '31 december 2026', '5 Foo 2027', '31 Feb 2027'].map(readDay)).toEqual(['2027-01-05', '2027-01-05', '2026-12-31', '', '']);
});

test('the page starts in the language of the setting, or in the one of the last time', async () => {
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.language': 'en' }));
  await startLanguage();
  expect([language(), document.documentElement.lang, localStorage.getItem('language')]).toEqual(['en', 'en', 'en']);
  setLanguage('vi');
  vi.mocked(SettingsService.GetAll).mockImplementation(refusal);
  await startLanguage();
  expect(language()).toBe('en');
  localStorage.clear();
  await startLanguage();
  expect(language()).toBe('vi');
});

test('a page that did not wait for the setting is loaded again when it is another language', async () => {
  vi.useFakeTimers();
  let tell = (_: never) => {};
  vi.mocked(SettingsService.GetAll).mockReturnValue(new Promise((resolve) => (tell = resolve)) as never);
  const started = startLanguage();
  await vi.advanceTimersByTimeAsync(1000);
  await started;
  vi.useRealTimers();
  expect(language()).toBe('vi');
  tell(await answer({ 'app.language': 'en' }));
  await waitFor(() => expect(reload).toHaveBeenCalled());
  expect(localStorage.getItem('language')).toBe('en');
});

test('the switch saves, loads the page again and leads back to the settings', async () => {
  vi.mocked(ChatService.ListSessions).mockImplementation(() => answer([]));
  vi.mocked(TranslateService.ListDocuments).mockImplementation(() => answer([]));
  vi.mocked(ModelsService.GetModels).mockImplementation(() => answer(new View()));
  vi.mocked(SystemService.GetAppInfo).mockImplementation(() => answer(new AppInfo({ name: 'App', version: '1', os: 'windows' })));
  vi.mocked(SystemService.GetStartAtLogin).mockImplementation(() => answer(false));
  vi.mocked(SettingsService.GetAll).mockImplementation(() => answer({ 'app.welcomed': true, 'app.language': 'vi' }));
  vi.mocked(SettingsService.Set).mockImplementation(refusal);
  const { unmount } = render(<App />);
  fireEvent.click(await screen.findByRole('button', { name: 'Cài đặt' }));
  const english = await screen.findByRole('radio', { name: 'English' });
  fireEvent.click(english);
  await screen.findByRole('alert');
  expect(reload).not.toHaveBeenCalled(); // it was not saved

  vi.mocked(SettingsService.Set).mockImplementation(() => answer(true));
  fireEvent.click(english);
  await waitFor(() => expect(reload).toHaveBeenCalledOnce());
  expect(SettingsService.Set).toHaveBeenLastCalledWith('app.language', 'en');
  expect(localStorage.getItem('language')).toBe('en');
  unmount();

  await startLanguage();
  render(<App />);
  expect(await screen.findByRole('radiogroup', { name: 'Ngôn ngữ' })).toBeTruthy();
});

test('words that were typed elsewhere are not lost without a question', async () => {
  sessionStorage.setItem('language-changed', '1');
  vi.mocked(SettingsService.Set).mockImplementation(() => answer(true));
  await startLanguage();
  render(<App />);
  fireEvent.click(await screen.findByRole('button', { name: 'Dịch' }));
  fireEvent.change(await screen.findByRole('textbox'), { target: { value: 'Dear Mr. Hung' } });
  fireEvent.click(screen.getByRole('button', { name: 'Cài đặt' }));
  fireEvent.click(await screen.findByRole('radio', { name: 'English' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Huỷ' }));
  expect(SettingsService.Set).not.toHaveBeenCalled();
  fireEvent.click(await screen.findByRole('radio', { name: 'English' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Đổi ngôn ngữ' }));
  await waitFor(() => expect(reload).toHaveBeenCalledOnce());
});
